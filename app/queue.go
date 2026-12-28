package main

import (
	"strings"
	"time"
)

// Submit under a.mu. Reservation changes and the queue record commit together.
// Request-specific data (including passwords) lives only in the pending callback.
type work func(*agent)

func (a *agent) submit(path string, body row, daily bool) string {
	ensure(a.armed && len(a.pending) < 32, "Host busy or disabled")
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	q := &agent{db: a.db, tx: tx, stats: a.stats, available: a.available, dir: a.dir, run: a.run}
	uid := q.prepare(path, body, daily)
	if daily {
		q.exec("UPDATE vm SET last=unixepoch() WHERE uid=?", uid)
	}
	must(tx.Commit())
	if q.task != nil {
		a.pending[q.jobID] = q.task
		select {
		case a.wake <- struct{}{}:
		default:
		}
	}
	return uid
}
func (a *agent) enqueue(v row, kind string, fn work) {
	a.jobID = nonce()
	a.exec("INSERT INTO operations(id,host,uid,name,kind,status) VALUES(?,(SELECT id FROM identity),?,?,?,'queued')", a.jobID, v["uid"], v["name"], kind)
	a.task = fn
}
func (a *agent) interruptJobs() {
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	_, e = tx.Exec(`UPDATE operations SET status='interrupted',finished=unixepoch(),error='Helper restarted', recovery='Inspect the VM before taking further action' WHERE status IN ('queued','running');
 UPDATE vm SET stage='Interrupted – review' WHERE stage NOT IN ('Ready','Failed') AND stage NOT LIKE '%review%'`)
	must(e)
	must(tx.Commit())
}
func (a *agent) claim() (row, work) {
	a.mu.Lock()
	defer a.mu.Unlock()
	jobs := a.query("SELECT * FROM operations WHERE status='queued' ORDER BY rowid LIMIT 1")
	if len(jobs) == 0 {
		return nil, nil
	}
	j := jobs[0]
	id := j.str("id")
	fn := a.pending[id]
	ensure(fn != nil, "Missing operation context")
	r, e := a.db.Exec("UPDATE operations SET status='running',started=unixepoch(),progress='Starting' WHERE id=? AND status='queued'", id)
	must(e)
	n, e := r.RowsAffected()
	must(e)
	ensure(n == 1, "Operation no longer pending")
	delete(a.pending, id)
	return j, fn
}
func (a *agent) runNext() bool {
	j, fn := a.claim()
	if fn == nil {
		return false
	}
	err := guard(func() { fn(a) })
	a.mu.Lock()
	defer a.mu.Unlock()
	status, msg, recovery := "completed", "", ""
	rows := a.query("SELECT stage FROM vm WHERE uid=?", j["uid"])
	if err != nil || len(rows) == 0 && j["kind"] != "delete" || len(rows) > 0 && rows[0]["stage"] != "Ready" {
		status, msg, recovery = "recovery required", "Operation stopped", "Inspect VM state before continuing"
		if err == nil && len(rows) > 0 && rows[0]["stage"] == "Failed" {
			status, msg, recovery = "failed", "Guest setup failed", "Review instance details"
		}
	}
	a.exec("UPDATE operations SET status=?,error=?,recovery=?,finished=unixepoch() WHERE id=?", status, msg, recovery, j["id"])
	return true
}
func (a *agent) worker() {
	for range a.wake {
		for {
			var ran bool
			if guard(func() { ran = a.runNext() }) != nil {
				time.Sleep(time.Second)
				continue
			}
			if !ran {
				break
			}
		}
	}
}
func lifecycle(kind string) bool {
	return kind == "start" || kind == "stop" || kind == "restart" || kind == "force"
}
func (a *agent) cancel(uid, id string) {
	jobs := a.query("SELECT kind FROM operations WHERE uid=? AND id=? AND status='queued'", uid, id)
	ensure(len(jobs) == 1 && lifecycle(jobs[0].str("kind")), "Only pending power requests can be cancelled")
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	_, e = tx.Exec("UPDATE operations SET status='cancelled',finished=unixepoch() WHERE id=?", id)
	must(e)
	_, e = tx.Exec("UPDATE vm SET stage='Ready' WHERE uid=? AND stage=?", uid, jobs[0]["kind"])
	must(e)
	_, e = tx.Exec("INSERT INTO log SELECT unixepoch(),name||' · Power request cancelled' FROM vm WHERE uid=?", uid)
	must(e)
	must(tx.Commit())
	delete(a.pending, id)
}

// Observe only. A running instance cannot prove that a restart succeeded.
func (a *agent) reconcile(uid, id string) {
	j := a.query("SELECT * FROM operations WHERE uid=? ORDER BY rowid DESC LIMIT 1", uid)
	ensure(len(j) == 1 && j[0]["id"] == id && (j[0]["status"] == "interrupted" || j[0]["status"] == "recovery required") && lifecycle(j[0].str("kind")), "No verifiable operation")
	v := a.one(uid)
	ensure(strings.Contains(v.str("stage"), "review") || v["stage"] == "Ready", "Instance busy")
	state := a.owned(v, false).str("status")
	ensure(state == "Running" || state == "Stopped", "Wait for a stable power state")
	kind := j[0].str("kind")
	status, msg := "failed", "Previous outcome unverified"
	if kind == "start" && state == "Running" || (kind == "stop" || kind == "force") && state == "Stopped" {
		status, msg = "completed", ""
	}
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	_, e = tx.Exec("UPDATE operations SET status=?,progress=?,error=?,recovery='',finished=unixepoch() WHERE id=?", status, "Verified "+state, msg, id)
	must(e)
	_, e = tx.Exec("UPDATE vm SET stage='Ready' WHERE uid=?", uid)
	must(e)
	_, e = tx.Exec("INSERT INTO log VALUES(unixepoch(),?)", v.str("name")+" · Verified "+state)
	must(e)
	must(tx.Commit())
}
