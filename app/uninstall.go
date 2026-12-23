package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const localCommand = "/usr/local/bin/dumbstack"

func linkLocalCommand() {
	must(os.MkdirAll(filepath.Dir(localCommand), 0755))
	must(os.Symlink(binary, localCommand))
}

// Keep the Incus guard and VM state independent of the application lifecycle.
func uninstallLocal(root string, run func(string, ...string) string) {
	path := func(name string) string { return filepath.Join(root, name) }
	ensure(edition == "local", "Use the Local installer for this command")
	marker, err := os.ReadFile(path(installDir + "/native"))
	ensure(err == nil && string(marker) == "v1", "A native Dumbstack installation is required")
	config, err := os.ReadFile(path("/etc/mynode/host"))
	ensure(err == nil && string(config) == hostEnvironment("local", "", ""), "This command requires a Local installation")

	units := []string{}
	unitDir := path("/etc/systemd/system")
	for _, name := range []string{"mynode.service", "mynode-helper.socket", "mynode-helper.service", "mynode-quota.service"} {
		file := filepath.Join(unitDir, name)
		info, err := os.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		ensure(err == nil && info.Mode().IsRegular(), "Check "+file)
		data, err := os.ReadFile(file)
		expected := "ExecStart=" + binary + " "
		if name == "mynode-helper.socket" {
			expected = "ListenStream=/run/mynode-helper.sock\n"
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
	if target, err := os.Readlink(path(localCommand)); err == nil && target == binary {
		must(os.Remove(path(localCommand)))
	}
	if err := os.Remove(path(binary)); err != nil && !os.IsNotExist(err) {
		must(err)
	}
	fmt.Println("Dumbstack Local removed. VMs, backups, configuration and network isolation retained.")
}
