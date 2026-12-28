package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const helperSchema = `CREATE TABLE IF NOT EXISTS vm(name TEXT PRIMARY KEY,uid TEXT UNIQUE,cpu INT,ram INT,disk INT,image TEXT,key TEXT,created INT,stage TEXT,node TEXT DEFAULT '',dns TEXT DEFAULT '',ip TEXT DEFAULT '',online INT DEFAULT 0,snaps TEXT DEFAULT '[]',extra INT DEFAULT 0,scheduled INT DEFAULT 0,last INT DEFAULT 0,folder TEXT DEFAULT 'default',retention INT DEFAULT 0,failure TEXT DEFAULT '',username TEXT DEFAULT 'clouduser',password_login INT DEFAULT 0);
 CREATE TABLE IF NOT EXISTS archives(file TEXT PRIMARY KEY,uid TEXT NOT NULL,created INTEGER NOT NULL,location TEXT NOT NULL,bytes INTEGER NOT NULL,scheduled INTEGER NOT NULL,meta TEXT NOT NULL,sha TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS volumes(uid TEXT,name TEXT PRIMARY KEY,gb INT);
 CREATE TABLE IF NOT EXISTS keys(name TEXT PRIMARY KEY,public TEXT);
 CREATE TABLE IF NOT EXISTS log(at INT,event TEXT);`
const portalSchema = `CREATE TABLE IF NOT EXISTS keys(name TEXT PRIMARY KEY,public TEXT); CREATE TABLE IF NOT EXISTS log(at INT,event TEXT)`

const operationSchema = `
CREATE TABLE identity(id TEXT PRIMARY KEY);
CREATE TABLE operations(
 id TEXT PRIMARY KEY, host TEXT NOT NULL, uid TEXT NOT NULL, name TEXT NOT NULL,
 kind TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('queued','running','completed','failed','cancelled','interrupted','recovery required')),
 progress TEXT NOT NULL DEFAULT 'Queued', created INTEGER NOT NULL DEFAULT (unixepoch()),
 started INTEGER, finished INTEGER, retries INTEGER NOT NULL DEFAULT 0,
 error TEXT NOT NULL DEFAULT '', recovery TEXT NOT NULL DEFAULT '');
CREATE UNIQUE INDEX active_vm ON operations(uid) WHERE status IN ('queued','running');
CREATE INDEX job_status ON operations(status);
`

var errSchema = errors.New("Dumbstack database migration blocked")

func migrate(db *sql.DB, dir string, helper bool) error {
	base, role := portalSchema, 101
	if helper {
		base, role = helperSchema, 102
	}
	var version, id, count int
	fail := func(msg string) error {
		return fmt.Errorf("%w: %s. Keep cloud.db and its backups. See docs/UPGRADE.md", errSchema, msg)
	}
	if db.QueryRow("PRAGMA user_version").Scan(&version) != nil || db.QueryRow("PRAGMA application_id").Scan(&id) != nil || db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND type='table'").Scan(&count) != nil {
		return fail("check database permissions and integrity")
	}
	if version < 0 || version > 1 || version == 1 && role != id || version == 0 && id != 0 {
		return fail("unsupported version or database role, check the installed release")
	}
	if count > 0 || version > 0 {
		probes := []string{"SELECT name,public FROM keys", "SELECT at,event FROM log"}
		if helper {
			probes = append(probes, "SELECT name,uid,cpu,ram,disk,image,key,created,stage,node,dns,ip,online,snaps,extra,scheduled,last,folder,retention,failure,username,password_login FROM vm", "SELECT file,uid,created,location,bytes,scheduled,meta,sha FROM archives", "SELECT uid,name,gb FROM volumes")
			if version == 1 {
				probes = append(probes, "SELECT id FROM identity", "SELECT id,host,uid,name,kind,status,progress,created,started,finished,retries,error,recovery FROM operations")
			}
		}
		if count != len(probes) {
			return fail("unexpected tables, check the service state directory")
		}
		for _, q := range probes {
			rows, e := db.Query(q + " LIMIT 0")
			if e != nil {
				return fail("incompatible table layout, review legacy migration")
			}
			rows.Close()
		}
	}
	if version == 1 {
		if helper {
			var host string
			if db.QueryRow("SELECT id FROM identity WHERE (SELECT count(*) FROM identity)=1").Scan(&host) != nil || !uidRE.MatchString(host) {
				return fail("missing or ambiguous host identity")
			}
		}
		return nil
	}
	if count > 0 {
		var result string
		if db.QueryRow("PRAGMA quick_check").Scan(&result) != nil || result != "ok" {
			return fail("integrity check failed")
		}
		path := filepath.Join(dir, "cloud.db.before-v1-"+nonce())
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil || f.Close() != nil {
			return fail("cannot create backup, check disk space and permissions")
		}
		if _, e = db.Exec("VACUUM INTO ?", path); e != nil {
			return fail("backup failed, check free disk space")
		}
	}
	tx, e := db.Begin()
	if e != nil {
		return fail("cannot begin transaction")
	}
	defer tx.Rollback()
	if _, e = tx.Exec(base); e == nil && helper {
		if _, e = tx.Exec(operationSchema); e == nil {
			_, e = tx.Exec("INSERT INTO identity VALUES(?)", nonce())
		}
	}
	if e == nil {
		_, e = tx.Exec(fmt.Sprintf("PRAGMA application_id=%d; PRAGMA user_version=1", role))
	}
	if e != nil || tx.Commit() != nil {
		return fail("cannot apply schema 1, check disk space and locks")
	}
	return nil
}
