package main

import (
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

type probe func(int, string, string, ...string) (string, error)

// Never propagate stdout, stderr, database content or error strings into the report.
func serviceChecks(report map[string]string, run probe) {
	for _, name := range []string{"incus.service", "dumbstack.service", "dumbstack-helper.service", "dumbstack-helper.socket", "dumbstack-guard.service", "dumbstack-quota.service", "dumbstack-agent.service"} {
		state, _ := run(3, "", "systemctl", "is-active", name)
		switch state {
		case "active", "inactive", "failed", "activating", "deactivating":
			report[name] = state
		default:
			report[name] = "unknown"
		}
	}
	for label, args := range map[string][]string{
		"VM bridge":              {"ip", "link", "show", "dev", "dumbstack0"},
		"IPv4 default route":     {"ip", "-4", "route", "show", "default"},
		"Guest guard chain":      {"nft", "list", "chain", "inet", "dumbstack_guard", "transit"},
		"Bridge isolation chain": {"nft", "list", "chain", "bridge", "dumbstack_ports", "isolation"},
	} {
		report[label] = "missing or inaccessible"
		if out, err := run(4, "", args[0], args[1:]...); err == nil && out != "" {
			report[label] = "present"
		}
	}
	if edition == "tailscale" {
		report["Tailscale"] = "not connected or unavailable"
		out, err := run(4, "", "tailscale", "status", "--json")
		var status struct{ BackendState string }
		if err == nil && json.Unmarshal([]byte(out), &status) == nil && status.BackendState == "Running" {
			report["Tailscale"] = "running"
		}
	}
}

func certStatus(data []byte, now time.Time) string {
	block, _ := pem.Decode(data)
	if block == nil {
		return "missing or inaccessible"
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "invalid"
	}
	if now.Before(cert.NotBefore) {
		return "not yet valid"
	}
	if !now.Before(cert.NotAfter) {
		return "expired"
	}
	if cert.NotAfter.Sub(now) < 30*24*time.Hour {
		return "expires within 30 days"
	}
	return "more than 30 days remaining"
}
func databaseChecks(report map[string]string, dir, label string, helper bool) {
	report[label] = "missing or inaccessible"
	db, e := sql.Open("sqlite3", "file:"+dir+"/cloud.db?mode=ro&_query_only=1&_busy_timeout=1500")
	if e != nil {
		return
	}
	defer db.Close()
	var check string
	if db.QueryRow("PRAGMA quick_check").Scan(&check) != nil {
		return
	}
	report[label] = "integrity check failed"
	if check != "ok" {
		return
	}
	var version, role int
	if db.QueryRow("PRAGMA user_version").Scan(&version) != nil || db.QueryRow("PRAGMA application_id").Scan(&role) != nil {
		return
	}
	switch {
	case version == 0 && role == 0:
		report[label] = "unversioned, review migration"
	case version == 1 && (helper && role == 102 || !helper && role == 101):
		report[label] = "schema 1, quick check passed"
	default:
		report[label] = "unsupported version or role"
		return
	}
	if helper {
		report["Backup files"] = "check metadata, file sizes and access"
		a := &agent{db: db, dir: dir}
		if guard(func() {
			for _, r := range a.query("SELECT file,location,bytes FROM archives") {
				a.checked(r)
			}
		}) == nil {
			report["Backup files"] = "recorded sizes match"
		}
	}
}

func doctor(asJSON bool) {
	r := map[string]string{"Edition": edition, "Version": buildVersion, "Architecture": runtime.GOARCH, "Logical CPUs": fmt.Sprint(runtime.NumCPU()), "KVM": "unavailable", "Installation": "not detected"}
	if s, e := os.Stat("/dev/kvm"); e == nil && s.Mode()&os.ModeCharDevice != 0 {
		r["KVM"] = "device present"
	}
	if _, err := os.Lstat(portableMarker); err == nil {
		r["Installation"] = "single-file Local"
	} else if _, err := os.Lstat(installDir + "/native"); err == nil {
		r["Installation"] = "native, do not run fresh setup"
	} else if _, err := os.Lstat(installDir); err == nil {
		r["Installation"] = "legacy or incomplete, inspect before setup"
	}
	var fs syscall.Statfs_t
	if syscall.Statfs("/var/lib", &fs) == nil {
		r["Free GiB on /var/lib"] = fmt.Sprint(fs.Bavail * uint64(fs.Bsize) >> 30)
	}
	if data, e := os.ReadFile("/proc/meminfo"); e == nil {
		for _, line := range strings.Split(string(data), "\n") {
			var kb uint64
			if _, e := fmt.Sscanf(line, "MemAvailable: %d kB", &kb); e == nil {
				r["Available MiB"] = fmt.Sprint(kb / 1024)
			}
		}
	}
	if edition == "lan" {
		data, _ := os.ReadFile("/etc/dumbstack/lan.crt")
		r["LAN certificate"] = certStatus(data, time.Now())
	}
	serviceChecks(r, commandOutput)
	r["VM uplinks"] = checkUplinks(commandOutput)
	r["Incus pool"] = "missing or inaccessible"
	var pool row
	if guard(func() { incusRead("storage-pools/dumbstack", &pool) }) == nil && pool["name"] == "dumbstack" {
		r["Incus pool"] = "present"
	}
	databaseChecks(r, "/var/lib/dumbstack", "Portal database", false)
	databaseChecks(r, "/var/lib/dumbstack-helper", "Helper database", true)
	if asJSON {
		must(json.NewEncoder(os.Stdout).Encode(r))
		return
	}
	keys := []string{}
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%-28s %s\n", k, r[k])
	}
}
