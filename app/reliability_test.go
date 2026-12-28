package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestVersionedMigration(t *testing.T) {
	for _, helper := range []bool{true, false} {
		dir := t.TempDir()
		db, err := sql.Open("sqlite3", filepath.Join(dir, "cloud.db"))
		must(err)
		defer db.Close()
		db.SetMaxOpenConns(1)
		base := portalSchema
		if helper {
			base = helperSchema
		}
		_, err = db.Exec(base)
		must(err)
		_, err = db.Exec("INSERT INTO keys VALUES('desktop','public'); INSERT INTO log VALUES(1,'example')")
		must(err)
		if helper {
			_, err = db.Exec("INSERT INTO vm(name,uid,folder,retention) VALUES('example','id','daily',7);INSERT INTO archives VALUES('example','id',1,'daily',1,1,'{}','digest');INSERT INTO volumes VALUES('id','data',10)")
			must(err)
		}
		for range 2 {
			if e := migrate(db, dir, helper); e != nil {
				t.Fatal(e)
			}
		}
		files, _ := filepath.Glob(filepath.Join(dir, "cloud.db.before-*"))
		if len(files) != 1 {
			t.Fatal(files)
		}
		backup, err := sql.Open("sqlite3", files[0])
		must(err)
		defer backup.Close()
		for _, d := range []*sql.DB{db, backup} {
			var n int
			must(d.QueryRow("SELECT count(*) FROM keys WHERE name='desktop'").Scan(&n))
			if n != 1 {
				t.Fatal("lost key")
			}
			if helper {
				must(d.QueryRow("SELECT count(*) FROM vm JOIN archives USING(uid) JOIN volumes USING(uid) WHERE retention=7").Scan(&n))
				if n != 1 {
					t.Fatal("lost inventory")
				}
			}
		}
		if migrate(db, dir, !helper) == nil {
			t.Fatal("wrong database accepted")
		}
		_, err = db.Exec("PRAGMA user_version=99")
		must(err)
		if migrate(db, dir, helper) == nil {
			t.Fatal("future database accepted")
		}
	}
}

func TestDurablePowerQueue(t *testing.T) {
	a := testAgent(t)
	uid := nonce()
	a.insert(row{"name": "vm-01", "uid": uid, "username": "clouduser"})
	a.stage(a.one(uid), "Ready")
	path := "/api/vm/" + uid
	start := row{"action": "start", "confirm": "vm-01"}
	a.request(path, start)
	if guard(func() { a.request(path, start) }) == nil {
		t.Fatal("conflict allowed")
	}
	job := a.query("SELECT * FROM operations")[0]
	a.request(path, row{"action": "cancel-job", "operation": job["id"]})
	if a.runNext() || a.one(uid)["stage"] != "Ready" {
		t.Fatal("cancel did not release VM")
	}
	a.request(path, start)
	j, _ := a.claim()
	if j["id"] == job["id"] {
		t.Fatal("reused ID")
	}
	a.db.Close()
	b := newAgent(a.dir, true)
	defer b.db.Close()
	if b.runNext() || b.query("SELECT * FROM operations WHERE id=?", j["id"])[0]["status"] != "interrupted" {
		t.Fatal("replayed job")
	}
	b.run = func(string, ...string) (string, error) {
		return encode([]row{{"name": "vm-01", "type": "virtual-machine", "status": "Running", "config": row{"user.dumbstack": uid}}}), nil
	}
	b.request(path, row{"action": "check-job", "operation": j["id"]})
	if b.one(uid)["stage"] != "Ready" || len(b.query("SELECT id FROM operations WHERE status='completed'")) != 1 {
		t.Fatal("unreconciled")
	}
}
func TestInterruptedCreate(t *testing.T) {
	a := testAgent(t)
	uid := a.request("/api/vm", row{"spec": exampleSpec("example")})
	a.db.Close()
	b := newAgent(a.dir, true)
	defer b.db.Close()
	job := b.query("SELECT * FROM operations")[0]
	if job["status"] != "interrupted" || strings.Contains(encode(job), "test-only-example") || b.runNext() {
		t.Fatal("unsafe recovery")
	}
	if guard(func() { b.request("/api/vm/"+uid, row{"action": "check-job", "operation": job["id"]}) }) == nil {
		t.Fatal("create reconciled as power action")
	}
}
func TestQueueRollback(t *testing.T) {
	a := testAgent(t)
	a.exec("CREATE TRIGGER refuse BEFORE INSERT ON operations BEGIN SELECT RAISE(ABORT,'unavailable');END")
	if guard(func() { a.request("/api/vm", row{"spec": exampleSpec("example")}) }) == nil || len(a.reservations()) != 0 || len(a.pending) != 0 {
		t.Fatal("partial reservation")
	}
}

func TestUnknownSchemaUnchanged(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite3", filepath.Join(dir, "cloud.db"))
	must(err)
	defer db.Close()
	_, err = db.Exec("CREATE TABLE legacy(data TEXT); INSERT INTO legacy VALUES('preserve')")
	must(err)
	if migrate(db, dir, true) == nil {
		t.Fatal("accepted unknown schema")
	}
	var data string
	must(db.QueryRow("SELECT data FROM legacy").Scan(&data))
	if data != "preserve" {
		t.Fatal("legacy data changed")
	}
}
func TestNoReplayOnDelete(t *testing.T) {
	a := testAgent(t)
	uid := nonce()
	a.insert(row{"name": "vm-01", "uid": uid, "username": "clouduser"})
	a.stage(a.one(uid), "Ready")
	a.request("/api/vm/"+uid, row{"action": "delete", "confirm": "vm-01"})
	j, _ := a.claim()
	a.db.Close()
	b := newAgent(a.dir, true)
	defer b.db.Close()
	if b.runNext() || b.query("SELECT status FROM operations WHERE id=?", j["id"])[0]["status"] != "interrupted" {
		t.Fatal("replayed deletion")
	}
	if b.one(uid)["stage"] == "Ready" {
		t.Fatal("unverified VM released")
	}
}

func TestDoctorRedaction(t *testing.T) {
	r := map[string]string{}
	serviceChecks(r, func(int, string, string, ...string) (string, error) { return "sensitive-output", nil })
	if strings.Contains(encode(r), "sensitive-output") {
		t.Fatal("raw command output exported")
	}
	a := testAgent(t)
	a.exec("INSERT INTO archives VALUES('invalid','private',0,'local',1,0,'sensitive-output','private')")
	databaseChecks(r, a.dir, "database", true)
	if r["Backup files"] != "check metadata, file sizes and access" || strings.Contains(encode(r), "private") {
		t.Fatal("unsafe archive diagnostics")
	}
}
func TestStagingSpace(t *testing.T) {
	fs := syscall.Statfs_t{Bsize: 4096, Bavail: 256}
	if hasSpace(fs, 64<<20) {
		t.Fatal("insufficient space accepted")
	}
	fs.Bavail = 32768
	if !hasSpace(fs, 64<<20) {
		t.Fatal("space check rejected adequate storage")
	}
}
