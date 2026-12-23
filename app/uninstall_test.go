package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalRemoval(t *testing.T) {
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(root, name) }
	write := func(name, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path(name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path(name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(installDir+"/native", "v1")
	write(binary, "fixture")
	write("/etc/dumbstack/host", "DUMBSTACK_MODE=lan\n")
	write("/var/lib/dumbstack-helper/cloud.db", "VM state")
	for _, unit := range []string{"dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service", "dumbstack-quota.service", "dumbstack-guard.service"} {
		write("/etc/systemd/system/"+unit, bundled("systemd/"+unit))
	}
	if err := os.MkdirAll(filepath.Dir(path(commandPath)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, path(commandPath)); err != nil {
		t.Fatal(err)
	}
	var calls []string
	run := func(cmd string, args ...string) string {
		calls = append(calls, cmd+" "+strings.Join(args, " "))
		return ""
	}
	if guard(func() { manage(root, "uninstall", run) }) == nil || len(calls) != 0 {
		t.Fatal("accepted LAN host")
	}
	write("/etc/dumbstack/host", hostEnvironment("local", "", ""))
	manage(root, "uninstall", run)
	if len(calls) != 2 || strings.Contains(calls[0], "guard") || calls[1] != "systemctl daemon-reload" {
		t.Fatal(calls)
	}
	for _, name := range []string{commandPath, binary, "/etc/systemd/system/dumbstack.service", "/etc/systemd/system/dumbstack-helper.socket", "/etc/systemd/system/dumbstack-helper.service", "/etc/systemd/system/dumbstack-quota.service"} {
		if _, err := os.Lstat(path(name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"/etc/dumbstack/host", "/var/lib/dumbstack-helper/cloud.db", "/etc/systemd/system/dumbstack-guard.service"} {
		if _, err := os.Stat(path(name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManageEditions(t *testing.T) {
	original := edition
	defer func() { edition = original }()
	for mode, config := range map[string]string{
		"local":     hostEnvironment("local", "", ""),
		"lan":       "DUMBSTACK_MODE=lan\nDUMBSTACK_LAN=192.168.1.8/24\nDUMBSTACK_HOST=lan\nORIGIN=https://192.168.1.8:9443\n",
		"tailscale": hostEnvironment("tailscale", "server.example.ts.net", "admin@example.com"),
	} {
		t.Run(mode, func(t *testing.T) {
			edition = mode
			root := t.TempDir()
			for file, contents := range map[string]string{installDir + "/native": "v1", "/etc/dumbstack/host": config, binary: "fixture"} {
				path := filepath.Join(root, file)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var calls []string
			serve := "{}"
			run := func(cmd string, args ...string) string {
				calls = append(calls, cmd+" "+strings.Join(args, " "))
				if cmd == "tailscale" {
					if mode != "tailscale" {
						t.Fatal("unexpected Tailscale operation")
					}
					return serve
				}
				return "active"
			}
			for _, action := range []string{"status", "start", "restart", "stop", "uninstall"} {
				calls = nil
				if mode == "tailscale" && action == "stop" {
					serve = `{"TCP":{"443":{"HTTPS":true}},"Web":{"server.example.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:8787"}}}}}`
				}
				manage(root, action, run)
				log := strings.Join(calls, "\n")
				if action == "status" && !strings.Contains(log, "systemctl show") {
					t.Fatal(log)
				}
				if action == "stop" && (!strings.Contains(log, "systemctl stop dumbstack.service") || strings.Contains(log, "quota")) {
					t.Fatal(log)
				}
				if mode == "tailscale" && action == "stop" && !strings.Contains(log, "--https=443 off") {
					t.Fatal(log)
				}
				if mode == "tailscale" && action == "start" && !strings.Contains(log, serveTarget) {
					t.Fatal(log)
				}
			}
			if mode == "tailscale" {
				serve = `{"TCP":{"443":{"HTTPS":true}},"Web":{"other":{}}}`
				calls = nil
				if guard(func() { manage(root, "stop", run) }) == nil || len(calls) != 1 {
					t.Fatal("unrelated Serve config changed")
				}
			}
		})
	}
}
