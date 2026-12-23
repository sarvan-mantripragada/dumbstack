package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReinstallChoice(t *testing.T) {
	for input, want := range map[string]bool{"1\n": true, "reinstall\n": true, "2\n": false, "q\n": false, "": false, "\n": false} {
		if chooseReinstall(strings.NewReader(input), &strings.Builder{}) != want {
			t.Fatal(input)
		}
	}
}

func TestReinstall(t *testing.T) {
	old := edition
	defer func() { edition = old }()
	for _, access := range []string{"local", "lan", "tailscale", "console"} {
		t.Run(access, func(t *testing.T) {
			edition = access
			if access == "console" {
				edition = "tailscale"
			}
			root := t.TempDir()
			path := func(name string) string { return filepath.Join(root, name) }
			write := func(name, value string) {
				must(os.MkdirAll(filepath.Dir(path(name)), 0755))
				must(os.WriteFile(path(name), []byte(value), 0600))
			}
			read := func(name string) string {
				b, e := os.ReadFile(path(name))
				must(e)
				return string(b)
			}
			env := hostEnvironment(access, "test.example.ts.net", "admin@example.com")
			if access == "lan" {
				env = "DUMBSTACK_MODE=lan\nDUMBSTACK_LAN=192.168.10.2/24\nORIGIN=https://192.168.10.2:9443\n"
				write("/etc/dumbstack/lan.key", "fixture")
				write("/etc/dumbstack/lan.crt", "fixture")
			}
			if access == "tailscale" {
				write("/etc/dumbstack/client", "fixture")
				write("/etc/dumbstack/secret", "fixture")
			}
			write("/etc/dumbstack/host", env)
			write(installDir+"/native", "v1")
			write("/etc/dumbstack/admin", "preserved")
			write("/etc/dumbstack/uplink", "fixture")
			write("/etc/dumbstack-guard.nft", "fixture")
			write("/var/lib/dumbstack-helper/cloud.db", "VM data")
			write("/etc/systemd/system/dumbstack-guard.service", "guard")
			fail := false
			run := func(cmd string, args ...string) string {
				if cmd == "tailscale" {
					if edition != "tailscale" {
						t.Fatal(cmd)
					}
					return "{}"
				}
				if args[0] == "show" {
					return "not-found"
				}
				if fail && args[0] == "is-active" {
					panic(refusal("startup failed"))
				}
				return ""
			}
			restore := func() { restoreApp(root, []byte("new"), run, func() {}) }
			fail = true
			if guard(restore) == nil {
				t.Fatal("accepted broken install")
			}
			for _, name := range []string{binary, commandPath, "/etc/systemd/system/dumbstack.service"} {
				if _, err := os.Lstat(path(name)); !os.IsNotExist(err) {
					t.Fatal(name)
				}
			}
			fail = false
			restore()
			if read("/etc/systemd/system/dumbstack-helper.service") != installationUnits(access)["dumbstack-helper.service"] {
				t.Fatal("guest access changed")
			}
			must(os.Remove(path(binary)))
			write(binary, "old")
			fail = true
			if guard(restore) == nil || read(binary) != "old" {
				t.Fatal("rollback")
			}
			fail = false
			restore()
			if read(binary) != "new" || read("/etc/dumbstack/admin") != "preserved" || read("/var/lib/dumbstack-helper/cloud.db") != "VM data" || read("/etc/systemd/system/dumbstack-guard.service") != "guard" {
				t.Fatal("unexpected file change")
			}
			write("/etc/systemd/system/dumbstack.service", "custom")
			if guard(restore) == nil || read("/etc/systemd/system/dumbstack.service") != "custom" {
				t.Fatal("custom service overwritten")
			}
		})
	}
}
