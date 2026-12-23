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
	write("/etc/mynode/host", "DUMBSTACK_MODE=lan\n")
	write("/var/lib/mynode-helper/cloud.db", "VM state")
	for _, unit := range []string{"mynode.service", "mynode-helper.socket", "mynode-helper.service", "mynode-quota.service", "mynode-guard.service"} {
		write("/etc/systemd/system/"+unit, bundled("systemd/"+unit))
	}
	if err := os.MkdirAll(filepath.Dir(path(localCommand)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, path(localCommand)); err != nil {
		t.Fatal(err)
	}
	var calls []string
	run := func(cmd string, args ...string) string {
		calls = append(calls, cmd+" "+strings.Join(args, " "))
		return ""
	}
	if guard(func() { uninstallLocal(root, run) }) == nil || len(calls) != 0 {
		t.Fatal("accepted LAN host")
	}
	write("/etc/mynode/host", hostEnvironment("local", "", ""))
	uninstallLocal(root, run)
	if len(calls) != 2 || strings.Contains(calls[0], "guard") || calls[1] != "systemctl daemon-reload" {
		t.Fatal(calls)
	}
	for _, name := range []string{localCommand, binary, "/etc/systemd/system/mynode.service", "/etc/systemd/system/mynode-helper.socket", "/etc/systemd/system/mynode-helper.service", "/etc/systemd/system/mynode-quota.service"} {
		if _, err := os.Lstat(path(name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"/etc/mynode/host", "/var/lib/mynode-helper/cloud.db", "/etc/systemd/system/mynode-guard.service"} {
		if _, err := os.Stat(path(name)); err != nil {
			t.Fatal(err)
		}
	}
}
