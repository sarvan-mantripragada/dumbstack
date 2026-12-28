package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var folderRE = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$")

func (a *agent) offline(v row, seed bool) {
	r := a.owned(v, true)
	d := r.object("expanded_devices")
	root := d.object("root")
	ensure(r.object("config")["boot.autostart"] == "false" && root["pool"] == "dumbstack" && root["path"] == "/" && root["type"] == "disk" && ((!seed && len(d) == 1) || (seed && len(d) == 2 && d.object("seed")["source"] == "cloud-init:config" && d.object("seed")["type"] == "disk")), "Unsafe backup devices")
}
func (a *agent) applySize(n string, s row) {
	a.inc("config", "set", n, "limits.cpu="+cpuConfig(s), "user.dumbstack.cpu="+fmt.Sprint(s.num("cpu")), "limits.memory="+fmt.Sprint(s.integer("ram"))+"MiB")
}
func (a *agent) operate(v, b row, daily bool) {
	op, t, n, id := b.str("action"), b.str("target"), v.str("name"), v.str("uid")
	defer func() {
		if recover() != nil {
			a.log(n + " · " + op + " failed")
			a.stage(v, "Operation needs review")
		}
	}()
	if v["stage"] != "Failed" {
		a.owned(v, slices.Contains(strings.Fields("resize disk snapshot discard restore reinstall"), op))
	}
	folder := b.str("folder")
	if folder == "" {
		folder = v.str("folder")
	}
	switch op {
	case "start", "restart":
		a.boot(v, op)
	case "force":
		a.inc("stop", n, "--force")
	case "stop":
		a.inc("stop", n)
	case "delete":
		if v["stage"] != "Failed" {
			removeNode(v)
			a.inc("delete", n, "--force")
			for _, vol := range a.query("SELECT name FROM volumes WHERE uid=?", id) {
				name := vol.str("name")
				ensure(regexp.MustCompile("^data-[a-f0-9]{12}$").MatchString(name), "Unexpected volume")
				a.inc("storage", "volume", "delete", "dumbstack", name)
			}
		}
		a.exec("DELETE FROM volumes WHERE uid=?", id)
		a.exec("DELETE FROM vm WHERE uid=?", id)
		a.log(n + " · Deleted")
		return
	case "schedule":
		a.exec("UPDATE vm SET scheduled=?,retention=?,folder=? WHERE uid=?", b["daily"], b.integer("retention"), folder, id)
	case "rename":
		ensure(a.lookup(t) == nil, "Name in use")
		if guestRemote() {
			a.guest(n, "", "tailscale", "set", "--hostname="+t)
		}
		a.guest(n, "", "sh", "-ec", `if command -v hostnamectl >/dev/null; then hostnamectl set-hostname "$1"; else echo "$1" > /etc/hostname && hostname "$1"; fi`, "sh", t)
		a.inc("stop", n)
		a.inc("move", n, t)
		a.exec("UPDATE vm SET name=? WHERE uid=?", t, id)
		v["name"] = t
		a.owned(v, true)
		a.boot(v, "start")
	case "resize":
		s := b.object("size")
		a.applySize(n, s)
		if s.num("disk") != v.num("disk") {
			a.inc("config", "device", "set", n, "root", fmt.Sprintf("size=%dGiB", s.integer("disk")))
		}
		a.exec("UPDATE vm SET cpu=?,ram=?,disk=? WHERE uid=?", s.num("cpu"), s.integer("ram"), s.integer("disk"), id)
	case "disk":
		vol := "data-" + nonce()[:12]
		a.inc("storage", "volume", "create", "dumbstack", vol, "--type=block", fmt.Sprintf("size=%dGiB", b.integer("gb")))
		a.exec("INSERT INTO volumes VALUES(?,?,?)", id, vol, b.integer("gb"))
		a.inc("config", "device", "add", n, vol, "disk", "pool=dumbstack", "source="+vol)
	case "snapshot", "discard", "restore":
		var snaps []string
		must(json.Unmarshal([]byte(v.str("snaps")), &snaps))
		a.inc("snapshot", map[string]string{"snapshot": "create", "discard": "delete", "restore": "restore"}[op], n, t)
		if op == "snapshot" {
			snaps = append(snaps, t)
		} else if op == "discard" {
			i := slices.Index(snaps, t)
			snaps = slices.Delete(snaps, i, i+1)
			a.exec("UPDATE vm SET extra=extra-disk WHERE uid=?", id)
		}
		a.exec("UPDATE vm SET snaps=? WHERE uid=?", encode(snaps), id)
	case "reinstall":
		pub := ""
		if v.str("key") != "" {
			must(a.db.QueryRow("SELECT public FROM keys WHERE name=?", v["key"]).Scan(&pub))
		}
		v["image"] = b["image"]
		a.provision(v, b.str("password"), pub, "", true)
		return
	case "export":
		a.export(v, folder, daily)
		a.exec("UPDATE vm SET extra=? WHERE uid=?", v["extra"], id)
	default:
		panic("invalid action")
	}
	a.stage(v, "Ready")
}
func (a *agent) archivePath(r row) string {
	dir := a.dir
	loc := r.str("location")
	if loc != "local" {
		folder, ok := strings.CutPrefix(loc, "folder:")
		ensure(ok && folderRE.MatchString(folder), "Invalid folder")
		for _, part := range []string{"backups", folder} {
			dir = filepath.Join(dir, part)
			info, err := os.Lstat(dir)
			ensure(os.IsNotExist(err) || err == nil && info.IsDir(), "Unsafe folder")
		}
	}
	ensure(downloadRoute.MatchString("/api/backup/"+r.str("file")), "Invalid file")
	return filepath.Join(dir, r.str("file"))
}
func (a *agent) checked(r row) string {
	path := a.archivePath(r)
	s, e := os.Lstat(path)
	ensure(e == nil && s.Mode().IsRegular() && s.Size() == int64(r.integer("bytes")), "Missing backup")
	return path
}
func (a *agent) inventory() ([]string, []row) {
	files, rows := []string{}, []row{}
	indexed := map[string]bool{}
	for _, r := range a.query("SELECT file,uid,created,location,bytes,scheduled FROM archives ORDER BY created DESC") {
		indexed[r.str("file")] = true
		if guard(func() { a.checked(r) }) == nil {
			files = append(files, r.str("file"))
			rows = append(rows, r)
		}
	}
	entries, _ := os.ReadDir(a.dir)
	for _, entry := range entries {
		file := entry.Name()
		if indexed[file] || !downloadRoute.MatchString("/api/backup/"+file) {
			continue
		}
		s, e := entry.Info()
		if e == nil && s.Mode().IsRegular() {
			rows = append(rows, row{"file": file, "location": "local", "created": s.ModTime().Unix(), "bytes": s.Size(), "scheduled": 0, "uid": nil})
			files = append(files, file)
		}
	}
	return files, rows
}
func (a *agent) download(w http.ResponseWriter, req *http.Request, file string) {
	rows := a.query("SELECT * FROM archives WHERE file=?", file)
	if len(rows) == 0 {
		_, items := a.inventory()
		for _, r := range items {
			if r["file"] == file && r["uid"] == nil {
				rows = append(rows, r)
			}
		}
	}
	ensure(len(rows) == 1, "Unknown backup")
	f, e := os.Open(a.checked(rows[0]))
	must(e)
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, req, file, time.Time{}, f)
}
func digestFile(path string) string {
	f, e := os.Open(path)
	must(e)
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	must(e)
	return hex.EncodeToString(h.Sum(nil))
}
func (a *agent) removeTemp(tmp row) { a.owned(tmp, true); a.inc("delete", tmp.str("name")) }
func (a *agent) export(v row, folder string, daily bool) {
	now := time.Now()
	n := v.str("name")
	file := fmt.Sprintf("%s-%d.tar.gz", n, now.UnixNano())
	loc := "folder:" + folder
	p := a.archivePath(row{"file": file, "location": loc})
	must(os.MkdirAll(filepath.Dir(p), 0700))
	owner := nonce()
	t := "xb-" + owner[:20]
	tmp := row{"uid": owner, "name": t}
	meta := row{"owner": owner}
	for _, k := range strings.Fields("name image key username password_login node cpu ram disk") {
		meta[k] = v[k]
	}
	a.inc("copy", n, t, "--instance-only", "--profile", "dumbstack-offline", "-c", "boot.autostart=false", "-c", "user.dumbstack="+owner)
	defer a.removeTemp(tmp)
	a.owned(tmp, true)
	for _, vol := range a.query("SELECT name FROM volumes WHERE uid=?", v["uid"]) {
		a.inc("config", "device", "remove", t, vol.str("name"))
	}
	a.offline(tmp, true)
	part := p + ".partial"
	defer os.Remove(part)
	a.inc("export", t, part, "--instance-only", "--compression=gzip")
	s, e := os.Lstat(part)
	must(e)
	ensure(s.Mode().IsRegular() && s.Size() > 0, "Empty backup")
	must(os.Chmod(part, 0600))
	sum := digestFile(part)
	must(os.Link(part, p))
	a.exec("INSERT INTO archives VALUES(?,?,?,?,?,?,?,?)", file, v["uid"], now.Unix(), loc, s.Size(), daily, encode(meta), sum)
	if days := v.integer("retention"); daily && days > 0 {
		for _, r := range a.query("SELECT * FROM archives WHERE uid=? AND scheduled=1 AND created<=? AND file<>?", v["uid"], now.Unix()-int64(days)*86400, file) {
			if guard(func() {
				path := a.checked(r)
				ensure(digestFile(path) == r["sha"], "Backup mismatch")
				must(os.Remove(path))
				a.exec("DELETE FROM archives WHERE file=?", r["file"])
			}) != nil {
				a.log(n + " · Backup retention needs review")
			}
		}
	}
}
func (a *agent) recoverVM(uid string, b row) string {
	records := a.query("SELECT * FROM archives WHERE file=? AND uid=?", b.str("archive"), uid)
	ensure(len(records) == 1, "Unknown backup")
	r := records[0]
	path := a.checked(r)
	var m row
	must(json.Unmarshal([]byte(r.str("meta")), &m))
	ensure(uidRE.MatchString(m.str("owner")), "Invalid backup")
	original := b["action"] == "recover"
	disk := m.integer("disk")
	var v row
	if original {
		v = a.one(uid)
		ensure(v["stage"] == "Ready" && a.stats[uid]["status"] == "Stopped" && v["name"] == b["confirm"] && v["name"] == b["typed"] && v["snaps"] == "[]" && v.integer("extra") == 0, "Confirm a stopped VM without extra disks or snapshots")
		for _, k := range strings.Fields("name disk node image username password_login") {
			ensure(fmt.Sprint(m[k]) == fmt.Sprint(v[k]), "Restore as new instead")
		}
		a.reserve(v, 2*disk)
	} else {
		n := b.str("target")
		ensure(keyName.MatchString(n) && b["confirm"] == r["file"] && len(a.query("SELECT uid FROM vm WHERE name=?", n)) == 0, "Confirm archive and unused name")
		a.validate(m, nil, disk)
		uid = nonce()
		v = m
		v["name"] = n
		v["uid"] = uid
		v["node"] = ""
		v["extra"] = disk
		a.insert(v)
	}
	a.stage(v, "Restoring backup")
	a.enqueue(v, b.str("action"), func(a *agent) {
		defer func() {
			if recover() != nil {
				a.stage(v, "Restore needs review")
			}
		}()
		ensure(digestFile(path) == r["sha"], "Digest mismatch")
		t := "xi-" + nonce()[:20]
		tmp := row{"name": t, "uid": m["owner"]}
		a.inc("import", path, t, "--storage", "dumbstack")
		defer a.removeTemp(tmp)
		a.offline(tmp, true)
		if original {
			n := v.str("name")
			newName := "xr-" + nonce()[:20]
			old := "xo-" + nonce()[:20]
			a.owned(v, true)
			a.inc("copy", t, newName, "--instance-only", "--profile", "dumbstack", "-c", "boot.autostart=false", "-c", "user.dumbstack="+uid)
			a.owned(row{"name": newName, "uid": uid}, true)
			a.applySize(newName, v)
			a.inc("move", n, old)
			if guard(func() { a.inc("move", newName, n) }) != nil {
				if a.lookup(n) == nil {
					a.inc("move", old, n)
				}
				panic("swap failed")
			}
			a.owned(v, true)
			a.inc("config", "set", n, "boot.autostart=true")
			a.removeTemp(row{"name": old, "uid": uid})
		} else {
			a.provision(v, "", "", t, false)
		}
		a.exec("UPDATE vm SET extra=0 WHERE uid=?", uid)
		if original {
			a.stage(v, "Ready")
		}
	})
	return uid
}
