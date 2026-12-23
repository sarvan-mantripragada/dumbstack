package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const commandPath = "/usr/local/bin/dumbstack"

func linkCommand() {
	must(os.MkdirAll(filepath.Dir(commandPath), 0755))
	if target, err := os.Readlink(commandPath); err == nil && target == binary {
		return
	}
	must(os.Symlink(binary, commandPath))
}

// Keep the Incus guard and VM state independent of the application lifecycle.
func uninstallApp(root string, run func(string, ...string) string) {
	path := func(name string) string { return filepath.Join(root, name) }
	units := []string{}
	unitDir := path("/etc/systemd/system")
	for _, name := range []string{"dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service", "dumbstack-quota.service"} {
		file := filepath.Join(unitDir, name)
		info, err := os.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		ensure(err == nil && info.Mode().IsRegular(), "Check "+file)
		data, err := os.ReadFile(file)
		expected := "ExecStart=" + binary + " "
		if name == "dumbstack-helper.socket" {
			expected = "ListenStream=/run/dumbstack-helper.sock\n"
		}
		ensure(err == nil && strings.Contains(string(data), "\n"+expected), "Unrecognized unit "+name)
		units = append(units, name)
	}
	if len(units) > 0 {
		run("systemctl", append([]string{"disable", "--now"}, units...)...)
		for _, name := range units {
			must(os.Remove(filepath.Join(unitDir, name)))
		}
	}
	run("systemctl", "daemon-reload")
	if target, err := os.Readlink(path(commandPath)); err == nil && target == binary {
		must(os.Remove(path(commandPath)))
	}
	if err := os.Remove(path(binary)); err != nil && !os.IsNotExist(err) {
		must(err)
	}
	fmt.Println("Dumbstack removed. VMs, backups, configuration and network isolation retained.")
}
