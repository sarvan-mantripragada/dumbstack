package main

import (
	"fmt"
	"golang.org/x/term"
	"os"
	"os/exec"
	"regexp"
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

func choose(prompt string, options ...string) string {
	fmt.Println("\n" + prompt)
	for i, o := range options {
		fmt.Printf("  %d   %s\n", i+1, o)
	}
	for {
		fmt.Print("› ")
		var answer string
		_, e := fmt.Scanln(&answer)
		ensure(e == nil && answer != "q", "Setup cancelled")
		for i := range options {
			if answer == fmt.Sprint(i+1) {
				return answer
			}
		}
		fmt.Println("Choose a number or q to cancel.")
	}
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

var sshAlias = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$")
var stageDir = regexp.MustCompile("^/tmp/dumbstack[.][A-Za-z0-9]{10}$")

func wizard() {
	ensure(term.IsTerminal(0), "Start setup in an interactive terminal")
	fmt.Println("\n  Dumbstack  /  Setup     ·     q to cancel")
	mode := choose("  Setup mode", "Local only  ·  This computer", "Private LAN ·  Server on your subnet", "Remote      ·  Private access over Tailscale")
	if mode == "1" {
		localSetup("local")
		return
	}
	target := choose("  Host  ·  Where will VMs run?", "This computer", "Remote server over SSH")
	access := "lan"
	if mode == "3" {
		access = "console"
		if choose("  VM access  ·  How will you connect?", "Private SSH over Tailscale + console", "Console only") == "1" {
			access = "tailscale"
		}
		fmt.Println("\n  Portal  ·  Private via host Tailscale in both modes. No VMs created.")
	}
	if target == "1" {
		localSetup(access)
		return
	}
	ensure(os.Geteuid() != 0, "Start setup as your normal laptop user to use your SSH configuration")
	fmt.Print("Server SSH alias › ")
	var alias string
	_, err := fmt.Scanln(&alias)
	ensure(err == nil && sshAlias.MatchString(alias), "Use an existing SSH alias")
	fmt.Printf("Copy this Linux amd64 installer to a private temporary directory on %s and open setup there.\n", alias)
	confirm("CONNECT")
	path, e := commandOutput(30, "", "ssh", alias, "mktemp -d /tmp/dumbstack.XXXXXXXXXX")
	ensure(e == nil && stageDir.MatchString(path), "Could not prepare server directory. Check SSH access.")
	file := path + "/dumbstack"
	src, e := os.Open("/proc/self/exe")
	must(e)
	defer src.Close()
	copyCmd := exec.Command("ssh", alias, "umask 077 && cat > "+file+" && chmod 700 "+file)
	copyCmd.Stdin = src
	must(copyCmd.Run())
	check, e := commandOutput(30, "", "ssh", alias, "sha256sum "+file)
	ensure(e == nil && strings.HasPrefix(check, digestFile("/proc/self/exe")+" "), "Server checksum failed")
	interactive("ssh", "-t", alias, file+" setup-host "+access)
}
func localSetup(access string) {
	ensure(access == "lan" || access == "local" || access == "tailscale" || access == "console", "Unknown VM access selection")
	if _, err := os.Lstat(installDir); err == nil {
		panic(refusal("Existing Dumbstack or MyNode installation detected. Files preserved. Run ./dumbstack doctor to check the installation."))
	}
	absent(installDir)
	absent("/etc/mynode")
	exe, err := os.Executable()
	must(err)
	if access == "lan" {
		fmt.Println("\n  Private LAN  ·  HTTPS on port 9443, browser console only")
	} else if access == "local" {
		fmt.Println("\n  Local only   ·  " + localOrigin + "\n  VM access    ·  Browser console")
		_, err := os.Stat("/dev/kvm")
		ensure(err == nil, "KVM unavailable. Check hardware virtualization before setup.")
	} else if os.Geteuid() != 0 || len(dependencyPlan()) > 0 {
		fmt.Println("\n  Checking host Tailscale…")
		portalIdentity()
		fmt.Println("  ✓ Connected · Portal hostname and owner verified")
	}
	if plan := dependencyPlan(); len(plan) > 0 {
		fmt.Println("\n  Packages  · ", strings.Join(plan, " "))
		if os.Geteuid() != 0 {
			fmt.Printf("  Install missing dependencies\n  sudo %q dependencies --apply\n", exe)
			confirm("CONTINUE")
			interactive("sudo", exe, "dependencies", "--apply")
		} else {
			nativeCommand([]string{"dependencies", "--apply"})
		}
	}
	ensure(len(dependencyPlan()) == 0, "Missing host dependencies")
	if os.Geteuid() != 0 {
		if access == "lan" {
			fmt.Printf("\n  Configure Incus, guest isolation, system services and subnet HTTPS.\n  sudo %q setup-host lan\n", exe)
		} else if access == "local" {
			fmt.Printf("\n  Configure Incus, private bridge, firewall guard and services.\n  sudo %q setup-host local\n", exe)
		} else {
			fmt.Printf("\n  Host setup  ·  Incus, private bridge, firewall guard and services\n  Portal      ·  Tailscale Serve\n  VM access   ·  %[2]s\n\n  sudo %[1]q setup-host %[2]s\n", exe, access)
		}
		confirm("CONTINUE")
		interactive("sudo", exe, "setup-host", access)
		return
	}
	requireRoot()
	installFresh(access)
}

func helperConfig(unit, access string) string {
	if access == "lan" || access == "console" || access == "local" {
		unit = strings.ReplaceAll(unit, "LoadCredential=client:/etc/mynode/client\n", "")
		unit = strings.ReplaceAll(unit, "LoadCredential=secret:/etc/mynode/secret\n", "")
	}
	return strings.Replace(unit, "[Service]", "[Service]\nEnvironment=DUMBSTACK_GUEST_ACCESS="+access, 1)
}
