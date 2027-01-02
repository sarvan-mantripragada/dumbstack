package main

import (
	"bufio"
	"fmt"
	"golang.org/x/term"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func guestRemote() bool {
	switch os.Getenv("DUMBSTACK_GUEST_ACCESS") {
	case "", "tailscale":
		return true
	case "console", "lan", "local":
		return false
	default:
		panic(refusal("Unknown VM access setting"))
	}
}

// Set by build.sh. The setup flow does not depend on the filename.
var edition = "local"

// Clear the active line only on interactive terminals. Keep logs line-oriented.
type setupProgress struct {
	out    io.Writer
	live   bool
	active bool
}

func (p *setupProgress) step(label string) {
	if p.live && p.active {
		fmt.Fprint(p.out, "\r\033[2K")
	}
	fmt.Fprint(p.out, "  Setting up > ", label)
	p.active = p.live
	if !p.live {
		fmt.Fprintln(p.out)
	}
}

func (p *setupProgress) finish() {
	if p.active {
		fmt.Fprintln(p.out)
		p.active = false
	}
}

func heading(label string) {
	if term.IsTerminal(1) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		label = "\033[1;36m" + label + "\033[0m"
	}
	fmt.Printf("\n  %s\n", label)
}
func serverRole(in io.Reader, out io.Writer) bool {
	fmt.Fprint(out, `
  Is this the server or the client?

    1   Server    Run VMs on this machine
    2   Client    Connect to the dashboard

  Choose 1 or 2  ·  q to quit  › `)
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
		case "1", "s", "server":
			return true
		case "2", "c", "client":
			return false
		case "q", "quit":
			panic(refusal("Setup cancelled"))
		}
		fmt.Fprint(out, "  Enter 1, 2 or q  › ")
	}
	panic(refusal("Setup cancelled"))
}

func clientInfo(mode string) string {
	if mode == "lan" {
		return `  1   Join the same subnet as your server.
  2   Open the HTTPS address shown by the server on port 9443.
  3   Compare the certificate fingerprint with the server.
      Sign in only if the full SHA-256 value matches.`
	}
	return `  1   Sign in to the Tailscale client with the server administrator’s account.
  2   Open the server’s private HTTPS address ending in .ts.net.
  3   Sign in with your Dumbstack administrator password.`
}

func wizard() {
	ensure(term.IsTerminal(0), "Start setup in an interactive terminal")
	label, ok := map[string]string{"local": "Local", "lan": "Private LAN", "tailscale": "Remote server · Tailscale client"}[edition]
	ensure(ok, "Unknown installer edition")
	heading("Dumbstack   /   " + label)
	fmt.Println("  ───────────────────────────────────────────────")
	if edition != "local" {
		if !serverRole(os.Stdin, os.Stdout) {
			heading("Connect from this device")
			fmt.Println(clientInfo(edition))
			fmt.Println("\n  No client installation required.\n  Run this same file on the server first if needed.\n ")
			return
		}
		heading("Server setup")

	}
	localSetup(edition)
}
func interactive(program string, args ...string) {
	cmd := exec.Command(program, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		panic(refusal("Could not run " + program + ". Check that it is installed and accessible."))
	}
}

func chooseReinstall(in io.Reader, out io.Writer) bool {
	fmt.Fprint(out, "\n  1   Reinstall\n  2   Exit\n\n  Choose 1 or 2  › ")
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
		case "1", "reinstall":
			return true
		case "", "2", "q", "exit":
			return false
		}
		fmt.Fprint(out, "  Enter 1 or 2  › ")
	}
	return false
}

// Earlier releases used a different service and storage namespace.
// Look for their native marker and guard without reading any credentials.
func previousLayout(root string) bool {
	dirs, err := filepath.Glob(filepath.Join(root, "opt", "*-managed", "native"))
	must(err)
	for _, marker := range dirs {
		name := strings.TrimSuffix(filepath.Base(filepath.Dir(marker)), "-managed")
		if name == "dumbstack" || name == "" {
			continue
		}
		guardPath := filepath.Join(root, "etc", "systemd", "system", name+"-guard.service")
		if _, err := os.Stat(guardPath); err == nil {
			return true
		}
	}
	return false
}

func localSetup(access string) {
	ensure(access == "lan" || access == "local" || access == "tailscale" || access == "console", "Unknown VM access selection")
	ensure(access == edition || (edition == "tailscale" && access == "console"), "Use the matching Dumbstack installer for this mode")
	if _, err := os.Lstat(installDir); err == nil {
		_, err := os.Stat(installDir + "/native")
		ensure(err == nil, "Legacy or incomplete installation. Run the installer with doctor to inspect it.")
		heading("Existing Dumbstack installation")
		fmt.Println("  Reinstall the app and keep VM data. Removed credentials must be set again.")
		if !chooseReinstall(os.Stdin, os.Stdout) {
			return
		}
		if os.Geteuid() == 0 {
			requireRoot()
			reinstall()
		} else {
			exe, e := os.Executable()
			must(e)
			fmt.Println("  Setting up > Reinstall")
			interactive("sudo", exe, "reinstall")
		}
		return
	}
	ensure(!previousLayout("/"), "Earlier installation detected. Keep using the previous release until the host is migrated.")
	absent(installDir)
	if access != "local" {
		absent("/etc/dumbstack")
	}
	exe, err := os.Executable()
	must(err)
	if os.Geteuid() != 0 {
		if access == "lan" {
			lan, _ := chooseLAN()
			selectedLAN = lan.Addr().String()
		} else if access == "local" {
			_, err := os.Stat("/dev/kvm")
			ensure(err == nil, "KVM unavailable. Check hardware virtualization before setup.")
		} else {
			fmt.Println("  Setting up > Checking the Tailscale client")
			portalIdentity()
		}
	}
	if plan := dependencyPlan(); len(plan) > 0 {
		fmt.Println("  Setting up > Installing dependencies")
		if os.Geteuid() != 0 {

			interactive("sudo", exe, "dependencies", "--apply")
		} else {
			nativeCommand([]string{"dependencies", "--apply"})
		}
	}
	ensure(len(dependencyPlan()) == 0, "Missing host dependencies")
	if os.Geteuid() != 0 {
		args := []string{exe, "setup-host", access}
		if selectedLAN != "" {
			args = append(args, selectedLAN)
		}
		interactive("sudo", args...)
		return
	}
	requireRoot()
	if access == "local" {
		startLocalFile()
		return
	}
	prepareHost(access, false)
}

func helperConfig(unit, access string) string {
	if access == "lan" || access == "console" || access == "local" {
		unit = strings.ReplaceAll(unit, "LoadCredential=client:/etc/dumbstack/client\n", "")
		unit = strings.ReplaceAll(unit, "LoadCredential=secret:/etc/dumbstack/secret\n", "")
	}
	return strings.Replace(unit, "[Service]", "[Service]\nEnvironment=DUMBSTACK_GUEST_ACCESS="+access, 1)
}
