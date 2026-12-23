package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func readText(path string) string {
	data, e := os.ReadFile(path)
	must(e)
	return strings.TrimSpace(string(data))
}
func number(s string) float64 { n, e := strconv.ParseFloat(s, 64); must(e); return n }
func incusRead(path string, out any) {
	c := http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", "/var/lib/incus/unix.socket")
	}}}
	res, e := c.Get("http://local/1.0/" + path)
	must(e)
	defer res.Body.Close()
	ensure(res.StatusCode == 200, "Incus unavailable")
	var envelope struct{ Metadata json.RawMessage }
	must(json.NewDecoder(res.Body).Decode(&envelope))
	must(json.Unmarshal(envelope.Metadata, out))
}
func instances() []row {
	var rows []row
	incusRead("instances?project=dumbstack&recursion=2", &rows)
	return rows
}
func checkHost() {
	ensure(os.Geteuid() != 0, "Run as the VM helper user")
	hardware()
	db, e := sql.Open("sqlite3", "file:/var/lib/dumbstack-helper/cloud.db?mode=ro&_query_only=1&_busy_timeout=3000")
	must(e)
	defer db.Close()
	a := &agent{db: db}
	a.query("SELECT username,password_login,folder,retention,failure FROM vm LIMIT 0")
	a.query("SELECT file,location,meta,sha FROM archives LIMIT 0")
	a.query("SELECT uid,gb FROM volumes LIMIT 0")
	a.query("SELECT public FROM keys LIMIT 0")
	ensure(len(a.query("SELECT uid FROM vm WHERE stage NOT IN ('Ready','Failed')")) == 0, "VM operations pending or need review")
	rows := instances()
	a.checkOwnership(rows)
	ensure(len(rows) == len(a.reservations()), "VM inventory mismatch")
	fmt.Println("Read-only host compatibility checks passed")
}
func hardware() {
	s, e := os.Stat("/dev/kvm")
	ensure(runtime.GOARCH == "amd64" && e == nil && s.Mode()&os.ModeCharDevice != 0, "KVM unavailable")
	for _, name := range strings.Fields("incus qemu-img mkisofs qemu-system-x86_64") {
		_, e := exec.LookPath(name)
		ensure(e == nil, "Missing "+name)
	}
	ensure(spiceAvailable(), "Missing SPICE")
}
func spiceAvailable() bool {
	out, _ := exec.Command("qemu-system-x86_64", "-spice", "help").CombinedOutput()
	return strings.Contains(string(out), "disable-ticketing")
}
func agentPreflight() {
	hardware()
	ensure(os.Getenv("ISOLATION_REVIEWED") == "yes" && os.Getenv("VM_TAG") == "tag:dumbstack", "Missing review")
	if guestRemote() {
		credential("client")
		credential("secret")
	}
	_, err := os.ReadFile("/etc/dumbstack/admin")
	ensure(err != nil, "Unexpected privileges")
	out, e := incusCommand("", "config", "get", "core.https_address")
	must(e)
	ensure(out == "", "Incus network listener")
	for _, name := range []string{"dumbstack", "dumbstack-offline"} {
		var p row
		incusRead("profiles/"+name+"?project=dumbstack", &p)
		d := p.object("devices")
		r := d.object("root")
		nic := d.object("eth0")
		ensure(r["pool"] == "dumbstack" && r["path"] == "/" && r["type"] == "disk" && ((name == "dumbstack-offline" && len(d) == 1) || (name == "dumbstack" && len(d) == 2 && nic["type"] == "nic" && nic["network"] == "dumbstack0")), "Unexpected profile")
	}
}
func (a *agent) checkOwnership(rows []row) {
	for _, r := range rows {
		v := a.one(r.object("config").str("user.dumbstack"))
		ensure(v["stage"] != "Failed" && r["name"] == v["name"] && r["type"] == "virtual-machine", "Unmanaged instance")
	}
}
func (a *agent) capacity(rows []row) row {
	var fs syscall.Statfs_t
	must(syscall.Statfs(a.dir, &fs))
	m := row{}
	for _, l := range strings.Split(readText("/proc/meminfo"), "\n") {
		f := strings.Fields(l)
		m[f[0]] = number(f[1])
	}
	ram, avail := math.Floor(m.num("MemTotal:")/1024), math.Floor(m.num("MemAvailable:")/1024)
	total := float64(fs.Blocks) * float64(fs.Bsize) / (1 << 30)
	free := float64(fs.Bavail) * float64(fs.Bsize) / (1 << 30)
	threads := runtime.NumCPU()
	cores := map[string]bool{}
	paths, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/topology/thread_siblings_list")
	for _, path := range paths {
		if b, e := os.ReadFile(path); e == nil {
			cores[string(b)] = true
		}
	}
	used := []float64{0, 0, 0}
	for _, v := range rows {
		used[0] += v.num("cpu")
		used[1] += v.num("ram")
		used[2] += v.num("disk") + v.num("extra")
	}
	cpu := any(0)
	if len(a.samples) > 0 {
		cpu = a.samples[len(a.samples)-1][1]
	}
	return row{"cpu": cpu, "cpu_budget": threads * 2, "threads": threads, "total": []float64{float64(max(len(cores), 1)), ram, math.Floor(total)}, "allocated": used, "ram": 100 * (1 - avail/ram), "disk": 100 * (1 - free/total), "free": []float64{max(0, float64(2*threads)-used[0]), max(0, min(ram-4096-used[1]-256*float64(len(rows)+1), avail-1280)), max(0, math.Floor(free)-20-used[2])}}
}
func hostCounters() row {
	f := strings.Fields(strings.SplitN(readText("/proc/stat"), "\n", 2)[0])
	total := 0.
	for _, s := range f[1:9] {
		total += number(s)
	}
	r := row{"total": total, "idle": number(f[4]) + number(f[5]), "time": time.Now().Unix()}
	uplinks := os.Getenv("DUMBSTACK_UPLINKS")
	for _, nic := range strings.Fields(strings.ReplaceAll(uplinks, ",", " ")) {
		for _, k := range []string{"rx", "tx"} {
			if data, e := os.ReadFile("/sys/class/net/" + nic + "/statistics/" + k + "_bytes"); e == nil {
				r[k] = r.num(k) + number(strings.TrimSpace(string(data)))
			}
		}
	}
	return r
}
func (a *agent) sample(old, cur row) {
	a.mu.Lock()
	defer a.mu.Unlock()
	dt := max(1, cur.num("time")-old.num("time"))
	cpu := 100 * (1 - (cur.num("idle")-old.num("idle"))/max(1, cur.num("total")-old.num("total")))
	pt := []any{cur["time"], max(0, min(100, cpu)), a.capacity(nil)["ram"], nil, nil}
	for i, k := range []string{"rx", "tx"} {
		if cur[k] != nil && old[k] != nil {
			pt[3+i] = max(0, cur.num(k)-old.num(k)) / dt / 1e6
		}
	}
	a.samples = append(a.samples, pt)
	if len(a.samples) > 361 {
		a.samples = a.samples[1:]
	}
}
func (a *agent) observe(item row) {
	id := item.object("config").str("user.dumbstack")
	v := a.one(id)
	ensure(item["name"] == v["name"] && item["type"] == "virtual-machine", "Mismatch")
	a.mu.Lock()
	old := a.stats[id]
	a.mu.Unlock()
	s := item.object("state")
	netBytes := 0.
	network := s.object("network")
	for k := range network {
		if strings.HasPrefix(k, "en") || strings.HasPrefix(k, "eth") {
			c := network.object(k).object("counters")
			netBytes += c.num("bytes_received") + c.num("bytes_sent")
		}
	}
	now := time.Now().Unix()
	cpu := s.object("cpu").num("usage")
	dt := max(1, float64(now)-old.num("time"))
	history, _ := old["history"].([][]float64)
	if old != nil {
		history = append(slices.Clone(history), []float64{max(0, cpu-old.num("cpu")) / 1e7 / dt / v.num("cpu"), math.Round(s.object("memory").num("usage") / (1 << 20)), max(0, netBytes-old.num("net")) / dt / 1024})
	}
	if len(history) > 60 {
		history = history[1:]
	}
	info := row{"time": now, "cpu": cpu, "net": netBytes, "history": history, "storage": s.object("disk").object("root")["usage"], "online": false, "status": item["status"]}
	if v["stage"] == "Ready" && item["status"] == "Running" && !guestRemote() {
		guard(func() { info["uptime"] = number(strings.Fields(a.guest(v.str("name"), "", "cat", "/proc/uptime"))[0]) })
	}
	if guestRemote() && v["stage"] == "Ready" && item["status"] == "Running" {
		guard(func() {
			up, status, _ := strings.Cut(a.guest(v.str("name"), "", "sh", "-ec", "cat /proc/uptime && exec tailscale status --json"), "\n")
			info["uptime"] = number(strings.Fields(up)[0])
			ts := parseTS(status)
			if ts["node"] == v["node"] {
				for _, k := range []string{"ip", "dns", "online"} {
					info[k] = ts[k]
				}
			}
		})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stats[id] = info
	if v.integer("scheduled") == 1 && now-int64(v.integer("last")) >= 86400 && len(a.jobs) < cap(a.jobs) {
		current := a.one(id)
		if current.integer("scheduled") == 1 && current["stage"] == "Ready" {
			a.action(id, row{"action": "export", "confirm": v["name"]}, true)
			a.exec("UPDATE vm SET last=? WHERE uid=?", now, id)
		}
	}
}
func (a *agent) monitor() {
	if a.armed {
		go func() {
			for {
				guard(func() {
					for _, item := range instances() {
						guard(func() { a.observe(item) })
					}
				})
				time.Sleep(10 * time.Second)
			}
		}()
	}
	var last row
	for {
		guard(func() {
			cur := hostCounters()
			if last != nil {
				a.sample(last, cur)
			}
			last = cur
		})
		time.Sleep(10 * time.Second)
	}
}

const marker = "/run/dumbstack-quota/ready"

func quotaReady() bool {
	s, e := os.Lstat(marker)
	return e == nil && s.Mode().IsRegular() && s.Sys().(*syscall.Stat_t).Uid == 0 && time.Since(s.ModTime()) < 12*time.Second
}
func scopeName(pid int, id string) string { return fmt.Sprintf("dumbstack-%s-%d.scope", id, pid) }
func limited(pid int, id string, cpu float64) bool {
	group := "/system.slice/" + scopeName(pid, id)
	if readText(fmt.Sprintf("/proc/%d/cgroup", pid)) != "0::"+group {
		return false
	}
	f := strings.Fields(readText("/sys/fs/cgroup" + group + "/cpu.max"))
	return len(f) == 2 && f[0] != "max" && number(f[0]) == cpu*number(f[1])
}
func scope(pid int, id string, cpu float64) {
	group := readText(fmt.Sprintf("/proc/%d/cgroup", pid))
	if group != "0::/system.slice/"+scopeName(pid, id) {
		ensure(group == "0::/system.slice/incus.service" || group == "0::/system.slice/dumbstack-quota.service", "Unexpected process")
		_, e := commandOutput(5, "", "/usr/bin/busctl", "--system", "call", "org.freedesktop.systemd1", "/org/freedesktop/systemd1", "org.freedesktop.systemd1.Manager", "StartTransientUnit", "ssa(sv)a(sa(sv))", scopeName(pid, id), "fail", "3", "Slice", "s", "system.slice", "CPUQuotaPerSecUSec", "t", strconv.Itoa(int(cpu*1e6)), "PIDs", "au", "1", strconv.Itoa(pid), "0")
		must(e)
	}
	for range 40 {
		if limited(pid, id, cpu) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	panic("quota")
}
func enforce(r row) {
	cfg := r.object("config")
	cpu := cfg.num("user.dumbstack.cpu")
	id, n := cfg.str("user.dumbstack"), r.str("name")
	if r["type"] != "virtual-machine" || r["status"] != "Running" || math.Mod(cpu, 1) != .5 {
		return
	}
	ensure(cpu <= 64 && uidRE.MatchString(id) && keyName.MatchString(n) && cfg["limits.cpu"] == cpuConfig(row{"cpu": cpu}), "Invalid quota")
	path := "/run/incus/dumbstack_" + n + "/qemu.pid"
	pid, e := strconv.Atoi(readText(path))
	must(e)
	proc := fmt.Sprintf("/proc/%d/", pid)
	exe, e := filepath.EvalSymlinks(proc + "exe")
	must(e)
	q, e := filepath.EvalSymlinks("/usr/bin/qemu-system-x86_64")
	must(e)
	args := strings.Split(readText(proc+"cmdline"), "\x00")
	matches := func(k, val string) bool {
		i := slices.Index(args, k)
		return i >= 0 && i+1 < len(args) && args[i+1] == val
	}
	ensure(pid > 1 && exe == q && matches("-name", n) && matches("-pidfile", path), "Unexpected QEMU")
	scope(pid, id, cpu)
}
func runQuota() {
	ensure(os.Geteuid() == 0 && os.Getenv("RUNTIME_DIRECTORY") == "/run/dumbstack-quota", "System service required")
	func() {
		cmd := exec.Command("/usr/bin/sleep", "15")
		must(cmd.Start())
		defer cmd.Wait()
		defer cmd.Process.Kill()
		scope(cmd.Process.Pid, "probe", .5)
	}()
	for {
		if guard(func() {
			for _, r := range instances() {
				enforce(r)
			}
			must(os.WriteFile(marker, nil, 0644))
		}) != nil {
			os.Remove(marker)
		}
		time.Sleep(3 * time.Second)
	}
}
