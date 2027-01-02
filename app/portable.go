package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const portableMarker = "/etc/dumbstack/portable"
const runtimeUnits = "/run/systemd/system"

func sameExecutable(path string, original os.FileInfo) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && os.SameFile(info, original)
}

func portableUnits() map[string]string {
	units := installationUnits("local")
	delete(units, "dumbstack-guard.service")
	for name, text := range units {
		text, _, _ = strings.Cut(text, "[Install]")
		text = strings.ReplaceAll(text, binary+" ", commandPath+" ")
		text = strings.ReplaceAll(text, "WorkingDirectory="+installDir, "WorkingDirectory=/")
		units[name] = text
	}
	return units
}

func portableSession(dir string, run serviceRunner, wait func()) {
	var created []string
	started := false
	defer func() {
		if started {
			run("systemctl", "stop", "dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service", "dumbstack-quota.service")
		}
		for _, file := range created {
			must(os.Remove(file))
		}
		if len(created) > 0 {
			run("systemctl", "daemon-reload")
		}
	}()
	units := portableUnits()
	for name := range units {
		absent(filepath.Join(dir, name))
		ensure(run("systemctl", "show", "-p", "LoadState", "--value", name) == "not-found", "Existing managed service. Stop and uninstall it before switching modes.")
	}
	for name, data := range units {
		file := filepath.Join(dir, name)
		newFile(file, []byte(data), 0644)
		created = append(created, file)
	}
	run("systemctl", "daemon-reload")
	started = true
	run("systemctl", "start", "dumbstack-helper.socket", "dumbstack-quota.service", "dumbstack-helper.service", "dumbstack.service")
	wait()
}

// The downloaded installer is transient. Never run a service from a
// user-writable location or follow a pre-existing link when installing.
func startLocalFile() {
	absent(commandPath)
	if _, err := os.Lstat("/etc/dumbstack"); !os.IsNotExist(err) {
		ensure(readText(portableMarker) == "v1", "Existing host configuration needs review")
	}
	checkParents()
	data, err := os.ReadFile("/proc/self/exe")
	must(err)
	newFile(commandPath, data, 0755)
	must(os.Chmod(commandPath, 0755))
	must(syscall.Exec(commandPath, []string{commandPath, "portable"}, os.Environ()))
}

func checkParents() {
	for path := filepath.Dir(commandPath); path != "/"; path = filepath.Dir(path) {
		info, e := os.Lstat(path)
		ensure(e == nil && info.IsDir() && info.Sys().(*syscall.Stat_t).Uid == 0 && info.Mode()&0022 == 0, "Expected protected parent directories for "+commandPath)
	}
}

func portableBinary() os.FileInfo {
	ensure(edition == "local", "Use the Local build for foreground mode")
	self, err := os.Stat("/proc/self/exe")
	must(err)
	ensure(sameExecutable(commandPath, self), "Place the Local executable directly at "+commandPath+" first. Do not overwrite a managed installation.")
	checkParents()
	ensure(self.Sys().(*syscall.Stat_t).Uid == 0 && self.Mode()&0022 == 0, "Expected a root-owned, protected executable")
	return self
}

func portable() {
	requireRoot()
	self := portableBinary()
	absent(installDir)
	lock, err := os.Open(commandPath)
	must(err)
	defer lock.Close()
	ensure(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "Already running")
	if _, err := os.Stat(portableMarker); os.IsNotExist(err) {
		absent("/etc/dumbstack")
		ensure(!previousLayout("/"), "Earlier installation detected")
		ensure(len(dependencyPlan()) == 0, "Install missing host packages with sudo dumbstack dependencies --apply")
		prepareHost("local", true)
	}
	ensure(readText(portableMarker) == "v1", "Unknown host layout")
	restoreConfig()
	ensure(readText("/etc/dumbstack/host") == strings.TrimSpace(hostEnvironment("local", "", "")), "Expected Local host")
	system("systemctl", "is-active", "dumbstack-guard.service")
	if _, err := os.Stat("/etc/dumbstack/admin"); os.IsNotExist(err) {
		resetLogin()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	portableSession(runtimeUnits, system, func() {
		verifyServices()
		fmt.Println("Dumbstack · " + localOrigin + " · Ctrl+C to stop")
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for sameExecutable(commandPath, self) {
			if _, err := os.Stat(stopRequest); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}
