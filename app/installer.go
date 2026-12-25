package main

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"dumbstack/install"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"golang.org/x/term"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const installDir = "/opt/dumbstack-managed"
const binary = installDir + "/dumbstack"

func nativeCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	mode := args[0]
	if os.Geteuid() == 0 {
		must(os.Setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin"))
	}
	if mode != "reinstall" && mode != "start" && mode != "stop" && mode != "restart" && mode != "status" && mode != "uninstall" && mode != "doctor" && mode != "mesh" && mode != "setup-host" && mode != "check-host" && mode != "install" && mode != "dependencies" && mode != "update" && mode != "agent" && mode != "quota" {
		return false
	}
	failure := guard(func() {
		if mode == "mesh" {
			meshCommand(args[1:])
			return
		}
		if mode == "setup-host" && len(args) == 3 && args[1] == "lan" {
			ip, err := netip.ParseAddr(args[2])
			ensure(err == nil && ip.Is4() && ip.IsPrivate(), "Expected private LAN IPv4")
			selectedLAN = ip.String()
			args = args[:2]
		}
		ensure(len(args) == 1 || len(args) == 2 && (mode == "setup-host" || mode == "dependencies" && args[1] == "--apply" || mode == "install" && (args[1] == "--lan" || args[1] == "--remote" || args[1] == "--console" || args[1] == "--plan" || args[1] == "--local") || mode == "update"), "Invalid arguments")
		switch mode {
		case "reinstall":
			requireRoot()
			reinstall()
		case "status", "start", "stop", "restart", "uninstall":
			ensure(os.Geteuid() == 0, "Run sudo dumbstack "+mode)
			manage("/", mode, system)
		case "doctor":
			if _, err := os.Stat("/dev/kvm"); err == nil {
				fmt.Println("KVM            Detected")
			} else {
				fmt.Println("KVM            Unavailable")
			}
			if _, err := os.Lstat(installDir + "/native"); err == nil {
				fmt.Println("Installation   Native installation detected. Do not run fresh setup.")
			} else if _, err := os.Lstat(installDir); err == nil {
				fmt.Println("Installation   Legacy or incomplete installation. Migration required. Keep existing files.")
			} else {
				fmt.Println("Installation   No managed directory detected")
			}
			for _, unit := range []string{"dumbstack.service", "dumbstack-agent.service"} {
				if _, err := commandOutput(4, "", "systemctl", "is-active", unit); err == nil {
					fmt.Println(unit, "active")
				}
			}
		case "setup-host":
			ensure(len(args) == 2, "Missing setup choice")
			localSetup(args[1])
		case "check-host":
			checkHost()
		case "agent":
			startAgent()
		case "quota":
			runQuota()
		case "install", "dependencies":
			if mode == "install" && len(args) == 2 && args[1] == "--console" {
				localSetup("console")
				return
			}
			if mode == "install" && len(args) == 2 && args[1] == "--lan" {
				localSetup("lan")
				return
			}
			if mode == "install" && len(args) == 2 && args[1] == "--remote" {
				localSetup("tailscale")
				return
			}
			if mode == "install" && len(args) == 2 && args[1] == "--local" {
				localSetup("local")
				return
			}
			if mode == "install" && len(args) == 1 {
				wizard()
				return
			}
			preview := mode == "install" || len(args) == 1
			if preview {
				heading("Dumbstack   /   " + edition)
			}
			packages := dependencyPlan()
			if preview && len(packages) == 0 {
				fmt.Println("No missing packages detected")
			}
			if preview && len(packages) > 0 {
				fmt.Println("Package command:", strings.Join(packages, " "))
			}
			if mode == "dependencies" && len(args) == 2 && len(packages) > 0 {
				requireRoot()

				cmd := exec.Command(packages[0], packages[1:]...)
				cmd.Stdin = os.Stdin
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				must(cmd.Run())
				return
			}
			return
		case "update":
			if len(args) == 1 {
				updateHost("")
			} else if args[1] == "--check" {
				latestRelease(edition, buildVersion, true, fetchRelease)
			} else {
				ensure(len(args[1]) == 64, "Use dumbstack update [--check] or supply a SHA256 digest")
				updateHost(args[1])
			}
		}
	})
	if failure != nil {
		if reason, ok := failure.(refusal); ok {
			fmt.Fprintln(os.Stderr, reason)
		} else {
			fmt.Fprintln(os.Stderr, "Operation stopped. Inspect local configuration before retrying.")
		}
		os.Exit(1)
	}
	return true
}
func dependencyPlan() []string {
	var cmd, pkgs []string
	if _, err := exec.LookPath("pacman"); err == nil {
		cmd = strings.Fields("pacman -S --needed")
		pkgs = strings.Fields("incus dnsmasq qemu-desktop edk2-ovmf nftables cdrtools iproute2")
	} else if _, err := exec.LookPath("apt-get"); err == nil {
		cmd = strings.Fields("apt-get install --no-install-recommends --no-upgrade --no-remove")
		pkgs = strings.Fields("incus incus-client dnsmasq-base qemu-system-x86 qemu-utils ovmf nftables genisoimage iproute2")
	} else {
		panic(refusal("Ubuntu or Arch required"))
	}
	count := len(cmd)
	for _, pkg := range pkgs {
		if pkg == "qemu-desktop" && spiceAvailable() {
			if _, err := exec.LookPath("qemu-img"); err == nil {
				continue
			}
		}
		if cmd[0] == "pacman" {
			if _, err := commandOutput(5, "", "pacman", "-Q", pkg); err == nil {
				continue
			}
		} else {
			if s, _ := commandOutput(5, "", "dpkg-query", "-W", "-f=\u0024{Status}", pkg); s == "install ok installed" {
				continue
			}
		}
		cmd = append(cmd, pkg)
	}
	if cmd[0] == "apt-get" && !spiceAvailable() {
		if _, err := commandOutput(5, "", "apt-cache", "show", "qemu-system-modules-spice"); err == nil {
			if s, _ := commandOutput(5, "", "dpkg-query", "-W", "-f=${Status}", "qemu-system-modules-spice"); s != "install ok installed" {
				cmd = append(cmd, "qemu-system-modules-spice")
			}
		}
	}
	if count == len(cmd) {
		return nil
	}
	return cmd
}
func requireRoot() {
	ensure(os.Geteuid() == 0 && term.IsTerminal(0), "Use an interactive root terminal after reviewing the plan")
	must(os.Setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin"))
}
func confirm(word string) {
	fmt.Printf("\n  Type %s to continue  › ", word)
	var answer string
	_, e := fmt.Scanln(&answer)
	ensure(e == nil && answer == word, "Cancelled")
}
func hidden(label string) string {
	fmt.Print("  ", label, "  › ")
	data, e := term.ReadPassword(0)
	fmt.Println()
	must(e)
	defer clear(data)
	ensure(len(data) > 0 && len(data) <= 1024, "Missing or invalid input")
	return string(data)
}
func newFile(path string, data []byte, mode os.FileMode) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
	must(e)
	defer f.Close()
	_, e = f.Write(data)
	must(e)
	must(f.Sync())
}
func absent(path string) {
	_, e := os.Lstat(path)
	ensure(os.IsNotExist(e), "Existing or inaccessible path "+path)
}
func system(cmd string, args ...string) string {
	s, e := commandOutput(150, "", cmd, args...)
	ensure(e == nil, "Failed step "+cmd+" "+strings.Join(args, " "))
	return s
}
func bundled(name string) string { b, e := install.Files.ReadFile(name); must(e); return string(b) }
func installationUnits(access string) map[string]string {
	units := map[string]string{}
	for _, file := range strings.Fields("systemd/dumbstack.service systemd/dumbstack-helper.service systemd/dumbstack-quota.service systemd/dumbstack-guard.service systemd/dumbstack-helper.socket") {
		name := filepath.Base(file)
		units[name] = bundled(file)
		if access == "lan" && name == "dumbstack.service" {
			units[name] = strings.Replace(units[name], "[Service]", "Requires=dumbstack-guard.service\nAfter=dumbstack-guard.service\n[Service]\nLoadCredential=lan.crt:/etc/dumbstack/lan.crt\nLoadCredential=lan.key:/etc/dumbstack/lan.key", 1)
		}
		if access == "local" || access == "lan" {
			units[name] = strings.ReplaceAll(units[name], " tailscaled.service", "")
		}
		if name == "dumbstack-helper.service" {
			units[name] = helperConfig(units[name], access)
		}
	}
	return units
}

func installFresh(access string) {
	progress := setupProgress{out: os.Stdout, live: term.IsTerminal(1) && os.Getenv("TERM") != "dumb"}
	defer progress.finish()
	progress.step("Checking host")
	absent(commandPath)
	hardware()
	for _, p := range []string{installDir, "/etc/dumbstack", "/etc/dumbstack-guard.nft", "/var/lib/dumbstack", "/var/lib/dumbstack-helper", "/sys/class/net/dumbstack0", "/run/dumbstack-helper.sock"} {
		absent(p)
	}
	for _, user := range []string{"dumbstack", "dumbstack-helper"} {
		for _, kind := range []string{"passwd", "group"} {
			_, e := commandOutput(5, "", "getent", kind, user)
			ensure(e != nil, "Existing service account")
		}
	}
	host, login, addr := "", "", localAddr
	var lan netip.Prefix
	var device string
	if access == "lan" {
		lan, device = chooseLAN()
		addr = lanAddress(lan)
	} else if access != "local" {
		addr = "127.0.0.1:8787"
		host, login = portalIdentity()
		var serve row
		must(json.Unmarshal([]byte(system("tailscale", "serve", "status", "--json")), &serve))
		ensure(len(serve) == 0, "Serve configuration already exists")
	}
	l, e := net.Listen("tcp4", addr)
	ensure(e == nil, "Port occupied")
	l.Close()
	var routes []row
	must(json.Unmarshal([]byte(system("ip", "-j", "-4", "route", "show")), &routes))
	uplink := ""
	for _, r := range routes {
		if r["dst"] == "default" {
			ensure(uplink == "", "Multiple uplinks require manual review")
			uplink = r.str("dev")
		} else if p, e := netip.ParsePrefix(r.str("dst")); e == nil {
			ensure(!p.Overlaps(netip.MustParsePrefix("172.31.255.0/24")), "Network conflict")
		}
	}
	ensure(regexp.MustCompile("^[a-zA-Z0-9_.-]{1,15}$").MatchString(uplink) && uplink != "tailscale0", "Review uplink")
	nft := strings.ReplaceAll(bundled("dumbstack.nft"), "{{UPLINK}}", uplink)
	if lan.IsValid() {
		nft += lanGuard(lan, device)
	}
	_, e = commandOutput(10, nft, "nft", "--check", "-f", "-")
	ensure(e == nil, "Cannot apply private bridge guard")
	units := installationUnits(access)
	for name := range units {
		absent("/etc/systemd/system/" + name)
		ensure(system("systemctl", "show", "-p", "LoadState", "--value", name) == "not-found", "Existing unit")
	}

	progress.finish()
	pw := hidden("Set password for website login (8–128 characters)")
	ensure(validPassword(pw) && pw == hidden("Repeat password"), "Invalid password or mismatch")
	salt, _ := hex.DecodeString(nonce())
	hash, e := pbkdf2.Key(sha256.New, pw, salt, 600000, 32)
	must(e)
	client, secret := "", ""
	if access == "tailscale" {
		client, secret = hidden("OAuth client ID"), hidden("OAuth secret")
	}
	progress.step("Starting Incus")
	system("systemctl", "start", "incus.service")
	ensure(system("incus", "config", "get", "core.https_address") == "", "Incus remote listener")
	for _, kind := range []string{"project", "storage", "network"} {
		var rows []row
		must(json.Unmarshal([]byte(system("incus", kind, "list", "--format=json")), &rows))
		for _, r := range rows {
			ensure(r["name"] != "dumbstack" && r["name"] != "dumbstack0", "Existing Incus resources")
		}
	}
	progress.step("Installing Dumbstack")
	must(os.Mkdir("/etc/dumbstack", 0700))
	must(os.Mkdir(installDir, 0755))
	data, e := os.ReadFile("/proc/self/exe")
	must(e)
	newFile(binary, data, 0755)
	fingerprint := ""
	env := hostEnvironment(access, host, login)
	if lan.IsValid() {
		cert, key, pin := lanCertificate(lan.Addr())
		newFile("/etc/dumbstack/lan.crt", cert, 0644)
		newFile("/etc/dumbstack/lan.key", key, 0600)
		fingerprint = pin
		env = "DUMBSTACK_MODE=lan\nDUMBSTACK_LAN=" + lan.String() + "\nDUMBSTACK_HOST=lan\nORIGIN=https://" + addr + "\n"
	}
	for name, value := range map[string]string{"admin": fmt.Sprintf("%x:%x", salt, hash), "client": client, "secret": secret, "host": env, "uplink": "DUMBSTACK_UPLINKS=" + uplink + "\n"} {
		if value == "" {
			continue
		}
		newFile("/etc/dumbstack/"+name, []byte(value), 0600)
	}
	for _, user := range []string{"dumbstack", "dumbstack-helper"} {
		system("useradd", "--system", "--user-group", "--home-dir", "/var/lib/"+user, "--no-create-home", "--shell", "/usr/sbin/nologin", user)
	}
	newFile("/etc/dumbstack-guard.nft", []byte(nft), 0600)
	for name, content := range units {
		newFile("/etc/systemd/system/"+name, []byte(content), 0644)
	}
	progress.step("Securing network")
	system("systemctl", "daemon-reload")
	system("systemctl", "enable", "--now", "dumbstack-guard.service")
	progress.step("Creating VM resources")
	system("incus", "project", "create", "dumbstack", "-c", "features.networks=false")
	system("incus", "storage", "create", "dumbstack", "dir")
	system("incus", "network", "create", "dumbstack0", "ipv4.address=172.31.255.1/24", "ipv4.nat=true", "ipv4.firewall=false", "ipv6.address=none")
	for _, p := range []string{"dumbstack", "dumbstack-offline"} {
		system("incus", "--project", "dumbstack", "profile", "create", p)
		system("incus", "--project", "dumbstack", "profile", "device", "add", p, "root", "disk", "path=/", "pool=dumbstack")
	}
	system("incus", "--project", "dumbstack", "profile", "device", "add", "dumbstack", "eth0", "nic", "name=eth0", "network=dumbstack0")
	newFile(installDir+"/native", []byte("v1"), 0600)
	progress.step("Starting services")
	system("systemctl", "enable", "--now", "incus.service", "dumbstack-helper.socket", "dumbstack-quota.service", "dumbstack-helper.service", "dumbstack.service")
	progress.step("Checking services")
	verifyServices()
	linkCommand()
	progress.finish()
	if lan.IsValid() {
		heading("Server ready")
		fmt.Println("  Dashboard    https://" + addr + "\n  SHA-256      " + fingerprint)
		return
	}
	if access == "local" {
		heading("Dashboard ready")
		fmt.Println("  " + localOrigin)
		return
	}
	progress.step("Connecting Tailscale")
	system("tailscale", "serve", "--bg", "http://127.0.0.1:8787")
	progress.finish()
	heading("Server ready")
	fmt.Println("  Dashboard    https://" + host)
}
func verifyServices() {
	time.Sleep(3 * time.Second)
	for _, unit := range []string{"dumbstack.service", "dumbstack-helper.service", "dumbstack-quota.service"} {
		system("systemctl", "is-active", unit)
	}
}
func updateNative(data []byte) {
	if target, err := os.Readlink(commandPath); err != nil || target != binary {
		absent(commandPath)
	}
	confirm("UPDATE")
	next := binary + "." + nonce()
	defer os.Remove(next)
	newFile(next, data, 0755)
	ensure(digestFile(next) == fmt.Sprintf("%x", sha256.Sum256(data)), "Staged update failed verification")
	prev := binary + ".previous-" + nonce()
	must(os.Link(binary, prev))
	must(os.Rename(next, binary))
	restart := func() {
		system("systemctl", "restart", "dumbstack-quota.service", "dumbstack-helper.service", "dumbstack.service")
		verifyServices()
	}
	if guard(restart) != nil {
		must(os.Rename(prev, binary))
		restart()
		panic(refusal("Restored previous binary"))
	}
	linkCommand()
	fmt.Println("Update complete. Previous binary retained at", prev)
}
