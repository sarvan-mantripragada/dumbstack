package main

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testAgent(t *testing.T) *agent {
	t.Helper()
	a := newAgent(t.TempDir(), true)
	t.Cleanup(func() { a.db.Close() })
	a.run = func(string, ...string) (string, error) { return "", errors.New("unavailable") }
	a.available = func(rows []row) row { return row{"threads": 4, "free": []float64{float64(2 - len(rows)), 4096, 100}} }
	return a
}
func exampleSpec(n string) map[string]any {
	return map[string]any{"name": n, "image": "Debian 13", "cpu": "1", "ram": 512, "disk": "4", "password": "test-only-example", "username": "clouduser"}
}
func TestNativePortal(t *testing.T) {
	a := testAgent(t)
	p := fixture(t, a.ServeHTTP)
	p.session(httptest.NewRecorder(), "fixture")
	t.Setenv("DUMBSTACK_HOST", "test-host")
	if !strings.Contains(check(t, p, request("GET", "/", ""), 200).Body.String(), `content="test-host"`) {
		t.Fatal("missing hostname")
	}
	check(t, p, request("POST", "/api/vm", encode(exampleSpec("test-vm"))), 200)
	a.runNext()
	w := check(t, p, request("GET", "/api/state", ""), 200)
	if !strings.Contains(w.Body.String(), `"stage":"Failed"`) || strings.Contains(w.Body.String(), "test-only-example") {
		t.Fatal("state")
	}
	data, e := os.ReadFile(filepath.Join(a.dir, "cloud.db"))
	if e != nil || strings.Contains(string(data), "test-only-example") {
		t.Fatal("password persistence")
	}
}
func TestNativeReservations(t *testing.T) {
	a := testAgent(t)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() { guard(func() { a.request("/api/vm", row{"spec": exampleSpec(fmt.Sprintf("vm-%d", i))}) }) })
	}
	wg.Wait()
	if len(a.reservations()) != 2 || len(a.pending) != 2 {
		t.Fatal("capacity")
	}
}
func TestNativeValidation(t *testing.T) {
	a := testAgent(t)
	for k, value := range map[string]any{"cpu": .25, "disk": 3, "ram": 511, "username": "root", "name": "--bad", "password": "short", "image": "unknown"} {
		spec := exampleSpec("guest-vm")
		spec[k] = value
		if guard(func() { a.request("/api/vm", row{"spec": spec}) }) == nil {
			t.Fatal(k)
		}
	}
	if len(a.pending) > 0 {
		t.Fatal("invalid requests queued")
	}
	if strings.Contains(cloudData(exampleSpec("test-vm"), ""), "test-only-example") {
		t.Fatal("seed contains password")
	}
	if !validPolicy("passwordauthentication no\npermitrootlogin no\nkbdinteractiveauthentication no", false, false) || validPolicy("passwordauthentication yes", true, true) {
		t.Fatal("SSH policy")
	}
}
func TestArchiveIsolation(t *testing.T) {
	a := testAgent(t)
	file := "guest-123.tar.gz"
	r := row{"file": file, "location": "folder:../data"}
	if guard(func() { a.archivePath(r) }) == nil {
		t.Fatal("path traversal")
	}
	must(os.Symlink(t.TempDir(), filepath.Join(a.dir, "backups")))
	r["location"] = "folder:default"
	if guard(func() { a.archivePath(r) }) == nil {
		t.Fatal("symlink")
	}
	newFile(filepath.Join(a.dir, file), []byte("archive"), 0600)
	files, _ := a.inventory()
	if len(files) != 1 || files[0] != file {
		t.Fatal("legacy archive")
	}
}
func TestOwnershipAndCleanup(t *testing.T) {
	a := testAgent(t)
	uid := a.request("/api/vm", row{"spec": exampleSpec("guest-vm")})
	deleted := false
	a.run = func(data string, args ...string) (string, error) {
		switch args[0] {
		case "image":
			return encode([]row{{"type": "virtual-machine", "architecture": "x86_64", "fingerprint": strings.Repeat("a", 64), "aliases": []row{{"name": "debian/13/cloud"}}}}), nil
		case "list":
			return encode([]row{{"type": "virtual-machine", "name": "guest-vm", "config": row{"user.dumbstack": nonce()}}}), nil
		case "delete":
			deleted = true
		}
		return "", errors.New("failed")
	}
	a.runNext()
	if deleted || a.one(uid)["stage"] != "Cleanup needs review" {
		t.Fatal("unowned VM cleanup")
	}
}
func TestNoPythonRuntime(t *testing.T) {
	for _, unit := range []string{"dumbstack", "dumbstack-helper", "dumbstack-quota"} {
		s := bundled("systemd/" + unit + ".service")
		if strings.Contains(s, "python") || !strings.Contains(s, "ExecStart="+binary+" ") {
			t.Fatal(unit)
		}
	}
}
func TestNativeSnapshotAndSchedule(t *testing.T) {
	a := testAgent(t)
	uid := a.request("/api/vm", row{"spec": exampleSpec("vm-01")})
	a.runNext()
	v := a.one(uid)
	a.stage(v, "Ready")
	a.stats[uid] = row{"status": "Stopped"}
	a.run = func(data string, args ...string) (string, error) {
		switch args[0] {
		case "list":
			return encode([]row{{"type": "virtual-machine", "name": "vm-01", "status": "Stopped", "config": row{"user.dumbstack": uid}}}), nil
		case "snapshot":
			return "", nil
		}
		return "", errors.New("unexpected command")
	}
	path := "/api/vm/" + uid
	for _, op := range []string{"snapshot", "discard"} {
		a.request(path, row{"action": op, "confirm": "vm-01", "target": "snap-01"})
		a.runNext()
		v = a.one(uid)
		if v["stage"] != "Ready" || (op == "snapshot") != (v.integer("extra") == 4) {
			t.Fatal(op)
		}
	}
	schedule := row{"action": "schedule", "confirm": "vm-01", "daily": true, "retention": 3, "folder": "weekly"}
	if guard(func() { a.request(path, schedule) }) == nil {
		t.Fatal("retention confirmation")
	}
	schedule["confirm_retention"] = true
	a.request(path, schedule)
	a.runNext()
	if a.one(uid).integer("retention") != 3 {
		t.Fatal("schedule")
	}
}
func TestUntrustedAgentBind(t *testing.T) {
	t.Setenv("DUMBSTACK_AGENT_IP", "0.0.0.0")
	if l, e := listenAgent(); e == nil {
		l.Close()
		t.Fatal("public listener")
	}
}

func TestRetryFailedDeployment(t *testing.T) {
	a := testAgent(t)
	spec := exampleSpec("retry-vm")
	body := row{"spec": spec}
	id := a.request("/api/vm", body)
	spec["retry"] = id
	rejectRetry := func() {
		t.Helper()
		if guard(func() { a.request("/api/vm", body) }) == nil {
			t.Fatal("accepted unsafe retry")
		}
	}
	rejectRetry()
	a.runNext()
	if !a.retryable(a.one(id)) {
		t.Fatal("expected clean failure")
	}
	rejectRetry() // Incus unavailable
	a.run = func(string, ...string) (string, error) { return `[{"name":"retry-vm"}]`, nil }
	rejectRetry()
	a.run = func(string, ...string) (string, error) { return "[]", nil }
	spec["ram"] = 8192
	rejectRetry()
	spec["ram"] = 1024
	spec["name"] = "another-vm"
	rejectRetry()
	spec["name"] = "retry-vm"
	a.exec("UPDATE operations SET kind='clone' WHERE uid=?", id)
	rejectRetry()
	a.exec("UPDATE operations SET kind='create' WHERE uid=?", id)
	if !a.retryable(a.one(id)) {
		t.Fatal("failed record lost")
	}
	next := a.request("/api/vm", body)
	rejectRetry()
	if id == next || a.one(next)["stage"] != "Queued" || a.one(next).integer("ram") != 1024 || len(a.query("SELECT * FROM vm")) != 1 || len(a.query("SELECT * FROM operations")) != 2 {
		t.Fatal("incorrect replacement")
	}
}
