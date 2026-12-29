package main

import (
	"context"
	"dumbstack/install"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func script(name string) string {
	b, e := install.Files.ReadFile("guest/" + name + ".sh")
	must(e)
	return string(b)
}
func commandOutput(seconds int, input, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("command failed")
	}
	return strings.TrimSpace(string(out)), nil
}
func incusCommand(data string, args ...string) (string, error) {
	timeout := 120
	switch args[0] {
	case "copy", "create", "rebuild", "import", "export", "snapshot":
		timeout = 7200
	case "exec":
		timeout = 1800
		if len(args) >= 4 && (args[3] == "true" || args[3] == "tailscale" || strings.Contains(strings.Join(args[3:], " "), "/proc/uptime")) {
			timeout = 10
		}
	}
	return commandOutput(timeout, data, "incus", append([]string{"--project", "dumbstack"}, args...)...)
}
func (a *agent) input(data string, args ...string) string {
	out, err := a.run(data, args...)
	must(err)
	return out
}
func (a *agent) inc(args ...string) string { return a.input("", args...) }
func (a *agent) guest(name, data string, args ...string) string {
	return a.input(data, append([]string{"exec", name, "--"}, args...)...)
}
func (a *agent) lookup(name string) row {
	ensure(keyName.MatchString(name), "Unsafe name")
	var rows []row
	must(json.Unmarshal([]byte(a.inc("list", name, "--format=json")), &rows))
	for _, r := range rows {
		if r["name"] == name {
			return r
		}
	}
	return nil
}
func (a *agent) owned(v row, stopped bool) row {
	r := a.lookup(v.str("name"))
	ensure(uidRE.MatchString(v.str("uid")) && r["type"] == "virtual-machine" && r.object("config")["user.dumbstack"] == v["uid"], "Ownership mismatch")
	ensure(!stopped || r["status"] == "Stopped", "Stop the VM first")
	return r
}
func (a *agent) boot(v row, op string) {
	n := v.str("name")
	fraction := math.Mod(v.num("cpu"), 1) != 0
	ensure(!fraction || quotaReady(), "Quota service unavailable")
	a.inc(op, n)
	if fraction {
		for range 15 {
			time.Sleep(time.Second)
			if guard(func() {
				r := a.owned(v, false)
				pid := r.object("state").integer("pid")
				ensure(pid > 1 && limited(pid, v.str("uid"), v.num("cpu")), "Quota missing")
			}) == nil {
				return
			}
		}
		a.owned(v, false)
		a.inc("stop", n, "--force")
		panic(refusal("Quota check failed"))
	}
}
func credential(name string) string {
	data, err := os.ReadFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), name))
	must(err)
	s := strings.TrimSpace(string(data))
	ensure(s != "", "Credential missing")
	return s
}

var nodeID = regexp.MustCompile("^[A-Za-z0-9_-]+$")

func tailAPI(method, path string, payload row) row {
	scope := "auth_keys"
	if strings.HasPrefix(path, "device/") {
		scope = "devices:core"
	}
	client := &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect") }}
	base := "https://api.tailscale.com/api/v2/"
	auth, err := client.PostForm(base+"oauth/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {credential("client")}, "client_secret": {credential("secret")}, "scope": {scope}, "tags": {os.Getenv("VM_TAG")}})
	must(err)
	defer auth.Body.Close()
	ensure(auth.StatusCode == 200, "OAuth unavailable")
	var token row
	must(json.NewDecoder(auth.Body).Decode(&token))
	ensure(token.str("access_token") != "", "Missing OAuth token")
	body := ""
	if payload != nil {
		body = encode(payload)
	}
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	must(err)
	req.Header.Set("Authorization", "Bearer "+token.str("access_token"))
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	must(err)
	defer res.Body.Close()
	if res.StatusCode == 404 && method == "DELETE" {
		return nil
	}
	ensure(res.StatusCode/100 == 2, "Tailnet request failed")
	var reply row
	if method != "DELETE" {
		must(json.NewDecoder(res.Body).Decode(&reply))
	}
	return reply
}
func removeNode(v row) {
	id := v.str("node")
	if id == "" {
		return
	}
	ensure(nodeID.MatchString(id), "Invalid device")
	device := tailAPI("GET", "device/"+id, nil)
	tags, _ := device["tags"].([]any)
	ensure(slices.Contains(tags, any(os.Getenv("VM_TAG"))) && device["hostname"] == v["name"], "Device mismatch")
	tailAPI("DELETE", "device/"+id, nil)
}
func parseTS(data string) row {
	var s row
	must(json.Unmarshal([]byte(data), &s))
	self := s.object("Self")
	ips, _ := self["TailscaleIPs"].([]any)
	ensure(len(ips) > 0 && nodeID.MatchString(self.str("ID")), "Guest identity missing")
	return row{"node": self["ID"], "ip": ips[0], "dns": strings.TrimSuffix(self.str("DNSName"), "."), "online": s["BackendState"] == "Running" && self["Online"] == true}
}
func (a *agent) enroll(v row) {
	k := tailAPI("POST", "tailnet/-/keys", row{"expirySeconds": 600, "capabilities": row{"devices": row{"create": row{"reusable": false, "ephemeral": false, "preauthorized": true, "tags": []string{os.Getenv("VM_TAG")}}}}})
	ensure(nodeID.MatchString(k.str("id")) && k.str("key") != "", "Invalid enrollment key")
	joined := false
	defer func() {
		if !joined {
			guard(func() { tailAPI("DELETE", "tailnet/-/keys/"+k.str("id"), nil) })
		}
	}()
	n := v.str("name")
	a.guest(n, k.str("key"), "sh", "-ec", script("enroll"), "sh", n)
	delete(k, "key")
	for range 20 {
		s := parseTS(a.guest(n, "", "tailscale", "status", "--json"))
		if s["online"] == true && s.str("dns") != "" {
			a.exec("UPDATE vm SET node=?,ip=?,dns=?,online=1 WHERE uid=?", s["node"], s["ip"], s["dns"], v["uid"])
			joined = true
			return
		}
		time.Sleep(2 * time.Second)
	}
	panic(refusal("Guest offline"))
}

const baseline = "PasswordAuthentication no\nKbdInteractiveAuthentication no\nPermitRootLogin no\n"

func cloudData(v row, pub string) string {
	user := v.str("username")
	alpine := strings.HasPrefix(v.str("image"), "Alpine ")
	files := []row{{"path": "/run/dumbstack-cloud-init", "content": "configured\n"}, {"path": "/etc/ssh/sshd_config.d/00-dumbstack.conf", "content": baseline}}
	users := []row{}
	if user != "root" {
		entry := row{"name": user, "lock_passwd": true, "shell": "/bin/ash"}
		if !alpine {
			entry["shell"] = "/bin/bash"
			entry["sudo"] = "ALL=(ALL) NOPASSWD:ALL"
			files = append(files, row{"path": "/etc/systemd/system/serial-getty@ttyS0.service.d/override.conf", "content": "[Service]\nExecStart=\nExecStart=-/sbin/agetty --autologin " + user + " --noclear %I 115200 linux\n"})
		}
		if pub != "" {
			entry["ssh_authorized_keys"] = []string{pub}
		}
		users = append(users, entry)
	}
	return "#cloud-config\n" + encode(row{"users": users, "write_files": files, "ssh_pwauth": false, "disable_root": true}) + "\n"
}
func (a *agent) waitAgent(n string) {
	for range 90 {
		if _, err := a.run("", "exec", n, "--", "true"); err == nil {
			return
		}
		time.Sleep(3 * time.Second)
	}
	panic(refusal("Agent timeout"))
}
func (a *agent) setupGuest(v row, pw string, clone bool, stage func(string)) {
	n, u := v.str("name"), v.str("username")
	alpine := strings.HasPrefix(v.str("image"), "Alpine ")
	guest := func(args ...string) string { return a.guest(n, "", args...) }
	stage("Waiting for cloud-init")
	svc := "ssh"
	if alpine {
		svc = "sshd"
		guest("sh", "-ec", "cloud-init status --wait || { test $? = 2 && test -f /var/lib/cloud/instance/boot-finished; }")
	} else {
		guest("cloud-init", "status", "--wait")
	}
	ensure(guest("cat", "/run/dumbstack-cloud-init") == "configured", "Missing marker")
	if alpine {
		stage("Checking Alpine repositories")
		guest("sh", "-ec", script("alpine-repo"), "sh", u)
		pkgs := []string{"apk", "add", "--no-cache", "openssh", "openssh-server", "sudo", "agetty", "nftables", "shadow"}
		if guestRemote() {
			pkgs = append(pkgs, "tailscale", "tailscale-openrc")
		}
		stage("Installing Alpine packages")
		guest(pkgs...)
		mode := "password"
		if !passwordMode(v) {
			mode = "key"
		}
		stage("Starting Alpine services")
		guest("sh", "-ec", script("alpine-setup"), "sh", u, mode, strconv.FormatBool(guestRemote()))
	} else {
		setupDebianGuest(guest, stage, guestRemote(), u != "root")
	}
	stage("Checking SSH security settings")
	if !validPolicy(guest("/usr/sbin/sshd", "-T"), false, false) {
		a.guest(n, baseline, "sh", "-ec", script("baseline"), "sh", svc)
		ensure(validPolicy(guest("/usr/sbin/sshd", "-T"), false, false), "Unsafe SSH")
	}
	if v.str("key") != "" {
		guest("test", "-s", "/home/"+u+"/.ssh/authorized_keys")
	}
	if !passwordMode(v) {
		return
	}
	if !clone {
		ensure(validPassword(pw), "Missing password")
		id, err := strconv.Atoi(guest("id", "-u", u))
		must(err)
		ensure((u == "root" && id == 0) || (u != "root" && id >= 1000), "System user")
		stage("Setting guest password")
		a.guest(n, u+":"+pw+"\n", "chpasswd")
		if !guestRemote() {
			return
		}
		match := "\nMatch User " + u + " Address 100.64.0.0/10,fd7a:115c:a1e0::/48 LocalAddress 100.64.0.0/10,fd7a:115c:a1e0::/48\n    PasswordAuthentication yes\n"
		if u == "root" {
			match += "    PermitRootLogin yes\n    AuthenticationMethods password\n    PubkeyAuthentication no\n"
		}
		a.guest(n, match, "sh", "-ec", `cat >> /etc/ssh/sshd_config && /usr/sbin/sshd -t && if command -v rc-service >/dev/null; then rc-service "$1" reload; else systemctl reload "$1"; fi`, "sh", svc)
	}
	if !guestRemote() {
		return
	}
	other := "root"
	if u == "root" {
		other = "clouduser"
	}
	for _, c := range [][3]string{{u, "100.64.0.2", "100.64.0.3"}, {u, "fd7a:115c:a1e0::2", "fd7a:115c:a1e0::3"}, {u, "192.0.2.1", "192.0.2.2"}, {u, "198.51.100.1", "198.51.100.2"}, {u, "100.64.0.2", "198.51.100.2"}, {u, "192.0.2.1", "100.64.0.3"}, {other, "100.64.0.2", "100.64.0.3"}} {
		allowed := c[0] == u && (privateMeshIP(c[1]) || strings.HasPrefix(c[1], "fd7a:")) && (privateMeshIP(c[2]) || strings.HasPrefix(c[2], "fd7a:"))
		settings := guest("/usr/sbin/sshd", "-T", "-C", fmt.Sprintf("user=%s,host=test,addr=%s,laddr=%s,lport=22", c[0], c[1], c[2]))
		ensure(validPolicy(settings, allowed, allowed && u == "root"), "SSH policy mismatch")
	}
}
func passwordMode(v row) bool { return v["password_login"] == true || v.integer("password_login") == 1 }
func validPolicy(raw string, allowed, root bool) bool {
	lines := map[string]bool{}
	for _, s := range strings.Split(strings.ToLower(raw), "\n") {
		lines[strings.Join(strings.Fields(s), " ")] = true
	}
	yes := func(v bool) string {
		if v {
			return "yes"
		}
		return "no"
	}
	return lines["passwordauthentication "+yes(allowed)] && lines["permitrootlogin "+yes(root)] && lines["kbdinteractiveauthentication no"] && (!root || lines["authenticationmethods password"] && lines["pubkeyauthentication no"])
}

// Keep package names host-controlled. A ready cloud image should boot even
// when its package mirror is unavailable. Never log guest command output.
func setupDebianGuest(guest func(...string) string, stage func(string), remote, needSudo bool) {
	stage("Checking guest packages")
	required := []string{"openssh-server"}
	if needSudo {
		required = append(required, "sudo")
	}
	if remote {
		required = append(required, "curl", "ca-certificates")
	}
	missing := strings.Fields(guest(append([]string{"sh", "-ec", missingPackages, "sh"}, required...)...))
	for _, pkg := range missing {
		ensure(slices.Contains(required, pkg), "Unexpected guest package")
	}
	if len(missing) > 0 {
		stage("Updating guest package lists")
		apt := []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-o", "Acquire::ForceIPv4=true", "-o", "Acquire::Retries=3", "-o", "DPkg::Lock::Timeout=120", "-o", "Acquire::Languages=none"}
		guest(append(apt, "-o", "APT::Update::Error-Mode=any", "update")...)
		stage("Installing " + strings.Join(missing, ", "))
		guest(append(append(apt, "install", "-y", "--no-remove", "--no-install-recommends"), missing...)...)
	}
	stage("Starting serial console")
	guest("systemctl", "daemon-reload")
	guest("systemctl", "enable", "serial-getty@ttyS0.service")
	guest("systemctl", "restart", "serial-getty@ttyS0.service")
	guest("systemctl", "is-active", "serial-getty@ttyS0.service")
	stage("Starting SSH")
	guest("ssh-keygen", "-A")
	guest("systemctl", "enable", "ssh.service")
	guest("systemctl", "restart", "ssh.service")
	guest("systemctl", "is-active", "ssh.service")
	if remote {
		stage("Installing Tailscale")
		guest("sh", "-ec", aptRemote)
	}
}

const missingPackages = `for pkg do
  status=$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null) || status=
  case "$status" in
    *" ok installed") ;;
    *) echo "$pkg" ;;
  esac
done`
const aptRemote = `
curl -fsSL --retry 3 --retry-all-errors --connect-timeout 15 https://tailscale.com/install.sh -o /run/ts-install
sh /run/ts-install
systemctl enable --now tailscaled
for service in ssh tailscaled serial-getty@ttyS0; do systemctl is-active "$service"; done`

func cpuConfig(v row) string { return strconv.Itoa(int(math.Ceil(v.num("cpu")))) }
func (a *agent) imageRef(image string) string {
	alias := images[image]
	ensure(alias != "", "Unsupported image")
	var catalog []struct {
		Type, Architecture, Fingerprint string
		Aliases                         []struct{ Name string }
	}
	must(json.Unmarshal([]byte(a.inc("image", "list", "images:", alias, "--format=json")), &catalog))
	for _, im := range catalog {
		if im.Type == "virtual-machine" && im.Architecture == "x86_64" && len(im.Fingerprint) == 64 {
			if _, err := hex.DecodeString(im.Fingerprint); err != nil {
				continue
			}
			for _, x := range im.Aliases {
				if x.Name == alias {
					return "images:" + im.Fingerprint
				}
			}
		}
	}
	panic(refusal("No compatible VM image"))
}
func (a *agent) provision(v row, pw, pub, parent string, reinstall bool) {
	n := v.str("name")
	step := "Preparing VM"
	joining := false
	creating := false
	stage := func(s string) { step = s; a.stage(v, s) }
	defer func() {
		if recover() != nil {
			state := "Cleanup needs review"
			if reinstall {
				state = "Reinstall needs review"
			} else if joining {
				state = "Enrollment needs review"
			} else if guard(func() {
				if creating && a.lookup(n) != nil {
					a.owned(v, false)
					a.inc("delete", n, "--force")
				}
			}) == nil {
				state = "Failed"
			}
			a.exec("UPDATE vm SET failure=?,online=0 WHERE uid=?", step, v["uid"])
			a.stage(v, state)
		}
	}()
	stage("Checking VM image")
	source := ""
	if parent == "" {
		source = a.imageRef(v.str("image"))
	}
	stage("Downloading and preparing disk")
	seed := cloudData(v, pub)
	if parent != "" {
		stage("Resetting identity offline")
		creating = true
		a.inc("copy", parent, n, "--instance-only", "--profile", "dumbstack-offline", "-c", "boot.autostart=false", "-c", "user.dumbstack="+v.str("uid"))
		a.owned(v, true)
		a.inc("config", "device", "remove", n, "seed")
		a.offline(v, false)
		a.boot(v, "start")
		a.waitAgent(n)
		a.guest(n, "", "sh", "-ec", script("reset"), "sh", n)
		a.inc("stop", n)
		a.inc("profile", "assign", n, "dumbstack")
	} else if reinstall {
		removeNode(v)
		a.exec("UPDATE vm SET node='',ip='',dns='',online=0 WHERE uid=?", v["uid"])
		a.inc("rebuild", source, n)
		a.input(seed, "config", "set", n, "cloud-init.user-data", "-")
		a.exec("UPDATE vm SET image=? WHERE uid=?", v["image"], v["uid"])
	} else {
		config := map[string]string{"user.dumbstack": v.str("uid"), "limits.cpu": cpuConfig(v), "user.dumbstack.cpu": fmt.Sprint(v["cpu"]), "limits.memory": fmt.Sprint(v["ram"]) + "MiB", "boot.autostart": "false", "security.secureboot": "false", "cloud-init.user-data": seed}
		creating = true
		a.input(encode(row{"config": config}), "create", source, n, "--vm", "--profile", "dumbstack", "--device", "root,size="+fmt.Sprint(v["disk"])+"GiB")
	}
	a.owned(v, true)
	if !reinstall {
		a.inc("config", "device", "add", n, "seed", "disk", "source=cloud-init:config")
	}
	stage("Booting VM with Incus")
	a.boot(v, "start")
	stage("Waiting for Incus agent")
	a.waitAgent(n)
	a.setupGuest(v, pw, parent != "", stage)
	if guestRemote() {
		stage("Joining tailnet")
		if parent != "" {
			var s row
			must(json.Unmarshal([]byte(a.guest(n, "", "tailscale", "status", "--json")), &s))
			ensure(s["BackendState"] == "NeedsLogin", "Clone identity mismatch")
		}
		joining = true
		a.enroll(v)
	}
	a.inc("config", "set", n, "boot.autostart=true")
	a.exec("UPDATE vm SET failure='' WHERE uid=?", v["uid"])
	stage("Ready")
}
