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
	case "console":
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
	ensure(cmd.Run() == nil, "Setup stopped")
}

var sshAlias = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$")
var stageDir = regexp.MustCompile("^/tmp/dumbstack[.][A-Za-z0-9]{10}$")

func wizard() {
	ensure(term.IsTerminal(0), "Start setup in an interactive terminal")
	fmt.Println("\n  dumbstack   /   Setup                           q · Cancel")
	target := choose("1 / 2    Where will your VMs run?", "On this laptop", "On a server I control from this laptop")
	access := "console"
	if choose("2 / 2    Reach individual VMs remotely?", "Yes · Install Tailscale in each VM for private access", "No · Use the portal console, without guest Tailscale") == "1" {
		access = "tailscale"
	}
	fmt.Println("\nThe portal uses the host’s existing Tailscale login. No public ports or VMs will be created.")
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
	ensure(access == "tailscale" || access == "console", "Unknown VM access selection")
	absent(installDir)
	absent("/etc/mynode")
	exe, err := os.Executable()
	must(err)
	fmt.Println("VM access ·", access)
	if plan := dependencyPlan(); len(plan) > 0 {
		fmt.Println("Missing packages ·", strings.Join(plan, " "))
		if os.Geteuid() != 0 {
			fmt.Printf("Package installation requires administrator access. Run sudo %q dependencies --apply\n", exe)
			confirm("CONTINUE")
			interactive("sudo", exe, "dependencies", "--apply")
		} else {
			nativeCommand([]string{"dependencies", "--apply"})
		}
	}
	ensure(len(dependencyPlan()) == 0, "Missing host dependencies")
	if os.Geteuid() != 0 {
		fmt.Printf("Configure Incus, private bridge, firewall guard, services and Tailscale Serve on this host with sudo %q setup-host %s\n", exe, access)
		confirm("CONTINUE")
		interactive("sudo", exe, "setup-host", access)
		return
	}
	requireRoot()
	installFresh(access)
}

func helperConfig(unit, access string) string {
	if access == "console" {
		unit = strings.ReplaceAll(unit, "LoadCredential=client:/etc/mynode/client\n", "")
		unit = strings.ReplaceAll(unit, "LoadCredential=secret:/etc/mynode/secret\n", "")
	}
	return strings.Replace(unit, "[Service]", "[Service]\nEnvironment=DUMBSTACK_GUEST_ACCESS="+access, 1)
}
