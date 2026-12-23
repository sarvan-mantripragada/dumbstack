package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func reinstall() {
	marker, err := os.Open(installDir + "/native")
	ensure(err == nil, "Run the installer on an existing native Dumbstack host")
	defer marker.Close()
	ensure(syscall.Flock(int(marker.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "Another reinstall is running")
	origin := installedOrigin("/")
	hardware()
	system("systemctl", "is-active", "mynode-guard.service")
	system("incus", "project", "show", "mynode")
	system("incus", "storage", "show", "mynode")
	system("incus", "network", "show", "mynode0")
	for _, user := range []string{"mynode", "mynode-helper"} {
		system("id", "-u", user)
	}
	data, err := os.ReadFile("/proc/self/exe")
	must(err)
	restoreApp("/", data, system, func() { time.Sleep(3 * time.Second) })
	heading("Reinstalled Dumbstack")
	fmt.Println("  Dashboard  " + origin)
}

func restoreApp(root string, data []byte, run serviceRunner, wait func()) {
	path := func(name string) string { return filepath.Join(root, name) }
	origin := installedOrigin(root)
	exists := func(name string) bool {
		info, err := os.Lstat(path(name))
		if os.IsNotExist(err) {
			return false
		}
		ensure(err == nil && info.Mode().IsRegular(), "Check "+name)
		return true
	}
	for _, name := range []string{"/etc/mynode/admin", "/etc/mynode/uplink", "/etc/mynode-guard.nft", "/etc/systemd/system/mynode-guard.service"} {
		ensure(exists(name), "Missing saved host file "+name)
	}
	access := edition
	serveMissing := false
	if edition == "lan" {
		ensure(exists("/etc/mynode/lan.key") && exists("/etc/mynode/lan.crt"), "Missing saved LAN credentials")
	}
	if edition == "tailscale" {
		client, secret := exists("/etc/mynode/client"), exists("/etc/mynode/secret")
		ensure(client == secret, "Incomplete guest enrollment credentials")
		if !client {
			access = "console"
		}
		serveMissing = !serveActive(origin, run)
	}
	link := path(commandPath)
	target, err := os.Readlink(link)
	needLink := os.IsNotExist(err)
	ensure(needLink || err == nil && target == binary, "Check "+commandPath)
	units := installationUnits(access)
	delete(units, "mynode-guard.service")
	missing := map[string]string{}
	for name, content := range units {
		file := "/etc/systemd/system/" + name
		if !exists(file) {
			ensure(run("systemctl", "show", "-p", "LoadState", "--value", name) == "not-found", "Conflicting service "+name)
			missing[name] = content
			continue
		}
		old, e := os.ReadFile(path(file))
		ensure(e == nil && string(old) == content, "Review modified unit "+name+" before reinstalling")
	}

	installed := path(binary)
	hadBinary := exists(binary)
	stage := installed + ".stage-" + nonce()
	defer os.Remove(stage)
	newFile(stage, data, 0755)
	previous := installed + ".previous-" + nonce()
	if hadBinary {
		must(os.Link(installed, previous))
	}
	created := []string{}
	linked, swapped := false, false
	failure := guard(func() {
		for name, content := range missing {
			file := path("/etc/systemd/system/" + name)
			newFile(file, []byte(content), 0644)
			created = append(created, name)
		}
		must(os.Rename(stage, installed))
		swapped = true
		if needLink {
			must(os.MkdirAll(filepath.Dir(link), 0755))
			must(os.Symlink(binary, link))
			linked = true
		}
		run("systemctl", "daemon-reload")
		run("systemctl", "enable", "mynode-helper.socket", "mynode-quota.service", "mynode-helper.service", "mynode.service")
		run("systemctl", "restart", "mynode-helper.socket", "mynode-quota.service", "mynode-helper.service", "mynode.service")
		wait()
		for name := range units {
			run("systemctl", "is-active", name)
		}
		if serveMissing {
			run("tailscale", "serve", "--bg", serveTarget)
		}
	})
	if failure == nil {
		if hadBinary {
			must(os.Remove(previous))
		}
		return
	}
	if swapped {
		if hadBinary {
			must(os.Rename(previous, installed))
		} else {
			must(os.Remove(installed))
		}
	} else if hadBinary {
		must(os.Remove(previous))
	}
	if linked {
		must(os.Remove(link))
	}
	for _, name := range created {
		run("systemctl", "disable", "--now", name)
		must(os.Remove(path("/etc/systemd/system/" + name)))
	}
	run("systemctl", "daemon-reload")
	if swapped && hadBinary && len(missing) == 0 {
		run("systemctl", "restart", "mynode-helper.socket", "mynode-quota.service", "mynode-helper.service", "mynode.service")
	}
	panic(failure)
}
