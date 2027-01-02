package main

import (
	"database/sql"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const stopRequest = "/run/dumbstack-portable.stop"

func removeIfPresent(file string) {
	if err := os.Remove(file); !os.IsNotExist(err) {
		must(err)
	}
}

// Only retain the edition and LAN binding needed to reuse the guarded VM network.
func clearConfig(root string) {
	path := func(name string) string { return filepath.Join(root, name) }
	config := path("/etc/dumbstack")
	mode := edition
	if edition == "lan" {
		_, binding, ok := strings.Cut(readText(filepath.Join(config, "host")), "DUMBSTACK_LAN=")
		ensure(ok, "Missing LAN binding")
		mode += " " + strings.Split(binding, "\n")[0]
	}
	if edition == "tailscale" {
		if _, err := os.Stat(filepath.Join(config, "client")); os.IsNotExist(err) {
			mode = "console"
		}
	}
	newFile(filepath.Join(config, "retained"), []byte(mode), 0600)
	for _, name := range strings.Fields("host admin lan.crt lan.key client secret") {
		removeIfPresent(filepath.Join(config, name))
	}
	must(os.RemoveAll(path("/var/lib/dumbstack")))
}

func restoreConfig() {
	const dir = "/etc/dumbstack/"
	data, err := os.ReadFile(dir + "retained")
	if os.IsNotExist(err) {
		return
	}
	must(err)
	mode, binding, _ := strings.Cut(string(data), " ")
	ensure(mode == edition || edition == "tailscale" && mode == "console", "Use the matching edition")
	files := map[string]string{"admin": loginVerifier()}
	switch mode {
	case "local":
		files["host"] = hostEnvironment("local", "", "")
	case "lan":
		prefix, e := netip.ParsePrefix(binding)
		ensure(e == nil && validLAN(prefix), "Invalid retained LAN")
		cert, key, pin := lanCertificate(prefix.Addr())
		files["lan.crt"], files["lan.key"] = string(cert), string(key)
		files["host"] = "DUMBSTACK_MODE=lan\nDUMBSTACK_LAN=" + binding + "\nDUMBSTACK_HOST=lan\nORIGIN=https://" + lanAddress(prefix) + "\n"
		fmt.Println("New LAN certificate SHA-256", pin)
	case "tailscale", "console":
		host, user := portalIdentity()
		files["host"] = hostEnvironment(mode, host, user)
		if mode == "tailscale" {
			files["client"] = hidden("OAuth client ID")
			files["secret"] = hidden("OAuth secret")
		}
	default:
		panic(refusal("Unknown retained edition"))
	}
	for name := range files {
		absent(dir + name)
	}
	for name, data := range files {
		newFile(dir+name, []byte(data), 0600)
	}
	must(os.Remove(dir + "retained"))
}

func checkRemovalPaths(mounts string, roots ...string) {
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		for _, root := range roots {
			ensure(f[4] != root && !strings.HasPrefix(f[4], root+"/"), "Unmount storage under "+root+" first")
		}
	}
}

func removeInstallation(all bool) {
	portableHost := false
	if _, err := os.Lstat(portableMarker); err == nil {
		portableBinary()
		absent(installDir)
		ensure(readText(portableMarker) == "v1" && readText("/etc/dumbstack/host") == strings.TrimSpace(hostEnvironment("local", "", "")), "Unexpected portable host")
		portableHost = true
	} else {
		installedOrigin("/")
	}
	roots := []string{"/var/lib/dumbstack", "/etc/dumbstack", installDir}
	if all {
		roots = append(roots, "/var/lib/dumbstack-helper")
	}
	checkRemovalPaths(readText("/proc/self/mountinfo"), roots...)
	if !portableHost {
		entries, e := os.ReadDir(installDir)
		must(e)
		for _, entry := range entries {
			name := entry.Name()
			ensure(entry.Type().IsRegular() && (name == "native" || name == "dumbstack" || strings.HasPrefix(name, "dumbstack.previous-") && uidRE.MatchString(strings.TrimPrefix(name, "dumbstack.previous-"))), "Review unexpected installation files before removing Dumbstack")
		}
	}
	if all {
		fmt.Println("Permanently delete all Dumbstack VMs, snapshots, extra disks, local backups and settings on this host.")
		confirm("DELETE-ALL")
		validatePurgeHost(system)
	}
	if portableHost {
		file, e := os.Open(commandPath)
		must(e)
		defer file.Close()
		newFile(stopRequest, nil, 0600)
		defer os.Remove(stopRequest)
		deadline := time.Now().Add(45 * time.Second)
		for syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			ensure(time.Now().Before(deadline), "Stop the foreground process first")
			time.Sleep(250 * time.Millisecond)
		}
		for name := range portableUnits() {
			absent(filepath.Join(runtimeUnits, name))
		}
	} else {
		lock, e := os.Open(installDir)
		must(e)
		defer lock.Close()
		ensure(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "Update in progress")
		if edition == "tailscale" {
			serveActive(installedOrigin("/"), system)
		}
		system("systemctl", "stop", "dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service", "dumbstack-quota.service")
	}
	if all {
		purgeVMs(system)
	}
	if !portableHost {
		manage("/", "uninstall", system)
		entries, e := os.ReadDir(installDir)
		must(e)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "dumbstack.previous-") && uidRE.MatchString(strings.TrimPrefix(entry.Name(), "dumbstack.previous-")) && entry.Type().IsRegular() {
				must(os.Remove(filepath.Join(installDir, entry.Name())))
			}
		}
	}
	if all {
		purgeHost(system)
		if !portableHost {
			must(os.Remove(installDir + "/native"))
			must(os.Remove(installDir))
		}
	} else {
		clearConfig("/")
		// A retained Local host can now be reopened by a single executable.
		if !portableHost && edition == "local" {
			newFile(portableMarker, []byte("v1"), 0600)
			must(os.Remove(installDir + "/native"))
			must(os.Remove(installDir))
		}
	}
	if portableHost {
		must(os.Remove(commandPath))
	}
	if all {
		fmt.Println("Dumbstack and its local VM data removed.")
	} else {
		fmt.Println("App and settings removed. VM data, backups and isolation retained.")
	}
}

// Reject foreign resources before issuing a single delete. Never use project
// force-delete, which could remove machines outside the helper inventory.
func purgePlan(a *agent, rows, volumes []row) []string {
	var plan []string
	ensure(len(a.query("SELECT uid FROM vm WHERE stage NOT IN ('Ready','Failed')")) == 0, "Resolve incomplete VM operations before erasing data")
	a.checkOwnership(rows)
	for _, vm := range rows {
		ensure(keyName.MatchString(vm.str("name")), "Unexpected VM name")
		plan = append(plan, "delete local:"+vm.str("name")+" --force")
	}
	for _, v := range volumes {
		if v.str("type") != "custom" {
			continue
		}
		name := v.str("name")
		ensure(regexp.MustCompile("^data-[a-f0-9]{12}$").MatchString(name) && len(a.query("SELECT name FROM volumes WHERE name=?", name)) == 1, "Unmanaged storage volume")
		plan = append(plan, "storage volume delete local:dumbstack "+name)
	}
	return plan
}

func validatePurgeHost(run serviceRunner) {
	ensure(readText("/etc/systemd/system/dumbstack-guard.service") == strings.TrimSpace(bundled("systemd/dumbstack-guard.service")), "Modified network guard")
	for _, user := range []string{"dumbstack", "dumbstack-helper"} {
		entry := strings.Split(run("getent", "passwd", user), ":")
		ensure(len(entry) == 7 && entry[0] == user && entry[5] == "/var/lib/"+user && entry[6] == "/usr/sbin/nologin", "Unexpected service account")
	}
	var net, pool row
	incusRead("networks/dumbstack0", &net)
	incusRead("storage-pools/dumbstack", &pool)
	ensure(net.str("type") == "bridge" && net.object("config").str("ipv4.address") == "172.31.255.1/24" && pool.str("driver") == "dir", "Unrecognized network or storage pool")
	for _, name := range []string{"dumbstack", "dumbstack-offline"} {
		var profile row
		incusRead("profiles/"+name+"?project=dumbstack", &profile)
		ensure(profile.object("devices").object("root").str("pool") == "dumbstack", "Unexpected profile")
	}
}

func purgeVMs(run serviceRunner) {
	const file = "/var/lib/dumbstack-helper/cloud.db"
	info, err := os.Lstat(file)
	ensure(err == nil && info.Mode().IsRegular(), "Missing VM inventory")
	db, err := sql.Open("sqlite3", "file:"+file+"?mode=ro&_query_only=1")
	must(err)
	defer db.Close()
	var volumes []row
	incusRead("storage-pools/dumbstack/volumes?project=dumbstack&recursion=1", &volumes)
	var machines []row
	incusRead("instances?project=dumbstack&recursion=1", &machines)
	ensure(machines != nil && volumes != nil, "Incomplete local inventory")
	plan := purgePlan(&agent{db: db}, machines, volumes)
	// Only cached images in this project's own namespace.
	var project row
	incusRead("projects/dumbstack", &project)
	ensure(project.object("config").str("features.images") == "true" && project.object("config").str("features.profiles") == "true", "Shared project namespace")
	var images []row
	incusRead("images?project=dumbstack&recursion=1", &images)
	for _, im := range images {
		ensure(im["cached"] == true && imageDigest.MatchString(im.str("fingerprint")), "Unmanaged project image")
	}
	for _, cmd := range plan {
		run("incus", append([]string{"--project", "dumbstack"}, strings.Fields(cmd)...)...)
	}
	for _, im := range images {
		run("incus", "--project", "dumbstack", "image", "delete", "local:"+im.str("fingerprint"))
	}
	for _, name := range []string{"dumbstack", "dumbstack-offline"} {
		run("incus", "--project", "dumbstack", "profile", "delete", "local:"+name)
	}
	run("incus", "project", "delete", "local:dumbstack")
	run("incus", "network", "delete", "local:dumbstack0")
	run("incus", "storage", "delete", "local:dumbstack")
}

func purgeHost(run serviceRunner) {
	const guardFile = "/etc/systemd/system/dumbstack-guard.service"
	ensure(readText(guardFile) == strings.TrimSpace(bundled("systemd/dumbstack-guard.service")), "Modified network guard")
	run("systemctl", "disable", "--now", "dumbstack-guard.service")
	run("nft", "delete", "table", "inet", "dumbstack_guard")
	must(os.Remove(guardFile))
	must(os.Remove("/etc/dumbstack-guard.nft"))
	run("systemctl", "daemon-reload")
	for _, user := range []string{"dumbstack", "dumbstack-helper"} {
		entry := strings.Split(run("getent", "passwd", user), ":")
		ensure(len(entry) == 7 && entry[0] == user && entry[5] == "/var/lib/"+user && entry[6] == "/usr/sbin/nologin", "Unexpected service account")
		run("userdel", user)
		must(os.RemoveAll("/var/lib/" + user))
	}
	must(os.RemoveAll("/etc/dumbstack"))
}
