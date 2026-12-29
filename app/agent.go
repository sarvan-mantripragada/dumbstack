package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/coder/websocket"
	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type row map[string]any

func (r row) str(k string) string { s, _ := r[k].(string); return s }
func (r row) num(k string) float64 {
	switch v := r[k].(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case string:
		if len(v) < 24 {
			n, e := strconv.ParseFloat(v, 64)
			if e == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
				return n
			}
		}
	}
	return 0
}
func (r row) integer(k string) int { return int(r.num(k)) }
func (r row) object(k string) row  { v, _ := r[k].(map[string]any); return v }
func nonce() string                { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func encode(v any) string          { data, err := json.Marshal(v); must(err); return string(data) }

// Abort only the current HTTP request or worker job. Never send raw tool errors to callers.
type refusal string

func ensure(ok bool, reason string) {
	if !ok {
		panic(refusal(reason))
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func guard(fn func()) (failure any) { defer func() { failure = recover() }(); fn(); return nil }

type agent struct {
	pins      map[string]imagePin
	db        *sql.DB
	dir       string
	armed     bool
	mu        sync.Mutex
	tx        *sql.Tx
	jobID     string
	task      work
	pending   map[string]work
	wake      chan struct{}
	stats     map[string]row
	samples   [][]any
	run       func(string, ...string) (string, error)
	available func([]row) row
}

var images = map[string]string{"Ubuntu 26.10": "ubuntu/26.10/cloud", "Debian 13": "debian/13/cloud", "Alpine 3.25": "alpine/3.25/cloud"}
var usernameRE = regexp.MustCompile("^[a-z][a-z0-9_]{0,30}$")
var uidRE = regexp.MustCompile("^[a-f0-9]{32}$")
var reserved = strings.Fields("daemon nobody bin sys sync sshd mail proxy backup games man news uucp lp irc list gnats www systemd messagebus polkitd syslog uuidd tss tcpdump dnsmasq sssd sudo adm staff users operator admin")

func (a *agent) query(q string, args ...any) []row {
	var rows *sql.Rows
	var err error
	if a.tx != nil {
		rows, err = a.tx.Query(q, args...)
	} else {
		rows, err = a.db.Query(q, args...)
	}
	must(err)
	defer rows.Close()
	names, err := rows.Columns()
	must(err)
	result := []row{}
	for rows.Next() {
		values := make([]any, len(names))
		ptr := make([]any, len(names))
		for i := range values {
			ptr[i] = &values[i]
		}
		must(rows.Scan(ptr...))
		r := row{}
		for i, k := range names {
			r[k] = values[i]
		}
		result = append(result, r)
	}
	must(rows.Err())
	return result
}
func (a *agent) exec(q string, args ...any) {
	if a.tx != nil {
		_, err := a.tx.Exec(q, args...)
		must(err)
		return
	}
	_, err := a.db.Exec(q, args...)
	must(err)
}
func (a *agent) log(msg string) { a.exec("INSERT INTO log VALUES(unixepoch(),?)", msg) }
func (a *agent) stage(v row, status string) {
	a.exec("UPDATE vm SET stage=? WHERE uid=?", status, v["uid"])
	a.exec("UPDATE operations SET progress=? WHERE uid=? AND status='running'", status, v["uid"])
	a.log(v.str("name") + " · " + status)
}
func newAgent(dir string, armed bool) *agent {
	ensure(filepath.IsAbs(dir), "Missing state directory")
	u := url.URL{Scheme: "file", Path: filepath.Join(dir, "cloud.db")}
	db, err := sql.Open("sqlite3", u.String()+"?_busy_timeout=5000")
	must(err)
	db.SetMaxOpenConns(1)
	a := &agent{db: db, dir: dir, armed: armed, pending: map[string]work{}, wake: make(chan struct{}, 1), stats: map[string]row{}, samples: [][]any{}, run: incusCommand}
	a.available = a.capacity
	if err := migrate(db, dir, true); err != nil {
		db.Close()
		panic(refusal(err.Error()))
	}
	if armed {
		a.interruptJobs()
	}
	return a
}
func (a *agent) reservations() []row { return a.query("SELECT * FROM vm WHERE stage!='Failed'") }

// Only retry cleanly removed creates. A clone or restore needs its original source.
func (a *agent) retryable(v row) bool {
	if v["stage"] != "Failed" || v.str("node") != "" || v.integer("extra") != 0 {
		return false
	}
	jobs := a.query("SELECT kind,status FROM operations WHERE uid=? ORDER BY rowid DESC LIMIT 1", v["uid"])
	return len(jobs) == 1 && jobs[0]["kind"] == "create" && jobs[0]["status"] == "failed"
}
func (a *agent) state() row {
	a.mu.Lock()
	defer a.mu.Unlock()
	vms := a.query("SELECT * FROM vm ORDER BY created DESC")
	volumes := map[string][]row{}
	for _, vol := range a.query("SELECT * FROM volumes") {
		uid := vol.str("uid")
		delete(vol, "uid")
		volumes[uid] = append(volumes[uid], vol)
	}
	for _, v := range vms {
		uid := v.str("uid")
		snaps := []string{}
		must(json.Unmarshal([]byte(v.str("snaps")), &snaps))
		v["snaps"] = snaps
		v["volumes"] = append([]row{}, volumes[uid]...)
		v["online"] = false
		v["status"] = "Unknown"
		if v["stage"] == "Failed" {
			v["retryable"] = a.retryable(v)
			v["status"] = "Removed"
			v["ip"] = ""
			v["dns"] = ""
		} else if s := a.stats[uid]; time.Now().Unix()-int64(s.integer("time")) < 45 {
			for _, k := range strings.Fields("online status uptime ip dns history storage") {
				if x, ok := s[k]; ok {
					v[k] = x
				}
			}
		}
	}
	host := a.available(a.reservations())
	host["samples"] = slices.Clone(a.samples)
	host["half_cpu"] = quotaReady()
	files, archives := a.inventory()
	return row{"operations": a.query("SELECT * FROM operations ORDER BY status IN ('queued','running') DESC,rowid DESC LIMIT 100"), "guest_tailscale": guestRemote(), "vms": vms, "host": host, "images": images, "events": a.query("SELECT * FROM log ORDER BY rowid DESC LIMIT 100"), "keys": a.query("SELECT name FROM keys"), "archives": archives, "backups": files, "enabled": a.armed}
}
func (a *agent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if err := recover(); err != nil {
			if reason, ok := err.(refusal); ok {
				reject(w, 409, string(reason))
			} else {
				reject(w, 503, "Host operation unavailable")
			}
		}
	}()
	path := r.URL.Path
	if r.Method == "GET" && path == "/api/state" {
		send(w, 200, a.state())
		return
	}
	ensure(a.armed, "Host disabled")
	if r.Method == "GET" && downloadRoute.MatchString(path) {
		a.download(w, r, filepath.Base(path))
		return
	}
	if r.Method == "GET" && consoleRoute.MatchString(path) {
		a.console(w, r, filepath.Base(path))
		return
	}
	ensure(r.Method == "POST" && vmRoute.MatchString(path), "Unknown operation")
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 12288))
	defer clear(data)
	var body row
	ensure(err == nil && json.Unmarshal(data, &body) == nil && body != nil, "Invalid request")
	send(w, 200, a.request(path, body))
}
func (a *agent) validate(v, old row, additional int) {
	cpu, ram, disk := v.num("cpu"), v.integer("ram"), v.integer("disk")
	minRam, minDisk := 512, 4
	if strings.HasPrefix(v.str("image"), "Ubuntu ") {
		minRam, minDisk = 1024, 5
	}
	ensure(cpu >= 0.5 && cpu <= 64 && math.Mod(cpu, .5) == 0 && (math.Mod(cpu, 1) == 0 || quotaReady()), "Invalid CPU allocation or quota service offline")
	ensure(ram >= minRam && ram <= 65536 && disk >= minDisk && disk <= 4096 && float64(ram) == v.num("ram") && float64(disk) == v.num("disk") && disk >= old.integer("disk"), "Check memory and disk sizes")
	host := a.available(a.reservations())
	free := host["free"].([]float64)
	ensure(cpu <= host.num("threads") && cpu-old.num("cpu") <= free[0] && float64(ram-old.integer("ram")) <= free[1] && float64(disk-old.integer("disk")+additional) <= free[2], "Insufficient capacity")
}
func validPassword(s string) bool {
	return len([]rune(s)) >= 8 && len([]rune(s)) <= 128 && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n\x00")
}
func (a *agent) insert(v row) {
	a.exec("INSERT INTO vm(name,uid,cpu,ram,disk,image,key,created,stage,username,password_login,extra) VALUES(?,?,?,?,?,?,?,unixepoch(),'Queued',?,?,?)", v["name"], v["uid"], v["cpu"], v["ram"], v["disk"], v["image"], v["key"], v["username"], v["password_login"], v.integer("extra"))
	a.log(v.str("name") + " · Queued")
}
func (a *agent) request(path string, body row) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ensure(a.armed, "Host disabled")
	if path != "/api/vm" && !strings.HasSuffix(path, "/clone") && (body["action"] == "cancel-job" || body["action"] == "check-job") {
		uid := strings.TrimPrefix(path, "/api/vm/")
		id := body.str("operation")
		ensure(uidRE.MatchString(uid) && uidRE.MatchString(id), "Invalid operation")
		if body["action"] == "cancel-job" {
			a.cancel(uid, id)
		} else {
			a.reconcile(uid, id)
		}
		return uid
	}
	return a.submit(path, body, false)
}
func (a *agent) prepare(path string, body row, daily bool) string {
	if path == "/api/vm" {
		v := body.object("spec")
		ensure(v != nil, "Missing specification")
		n := v.str("name")
		user := v.str("username")
		if user == "" {
			user = "clouduser"
			v["username"] = user
		}
		ensure(keyName.MatchString(n) && images[v.str("image")] != "" && usernameRE.MatchString(user) && !slices.Contains(reserved, user), "Invalid instance, image or login")
		root := user == "root"
		mode := v.str("access")
		ensure(root && mode == "root" || !root && (mode == "guest" || mode == ""), "Check login mode")
		pw := v.str("password")
		ensure(guestRemote() || pw != "", "Set a console password")
		key := v.str("key")
		pub := body.str("public")
		ensure(pw == "" || validPassword(pw), "Check password")
		ensure((key != "" || pw != "") && (!root || key == "") && (key == "") == (pub == ""), "Choose a password or key")
		if key != "" {
			parsed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub))
			ensure(keyName.MatchString(key) && keyData.MatchString(pub) && err == nil && strings.HasPrefix(pub, parsed.Type()+" "), "Invalid public key")
		}
		a.validate(v, nil, 0)
		if retry, ok := v["retry"]; ok {
			id := v.str("retry")
			ensure(retry != nil && uidRE.MatchString(id), "Invalid retry")
			old := a.one(id)
			ensure(old["name"] == n && a.retryable(old), "This deployment can no longer be retried")
			ensure(a.lookup(n) == nil, "An instance with this name still exists on the host")
			// submit holds the reservation lock and rolls this back if enqueue fails.
			a.exec("DELETE FROM vm WHERE uid=? AND stage='Failed'", id)
			a.log(n + " · Retrying deployment")
		} else {
			ensure(len(a.query("SELECT uid FROM vm WHERE name=?", n)) == 0, "Name in use")
		}
		// Whitelist fields so client input cannot set owner, enrollment or reservation metadata.
		vm := row{"name": n, "uid": nonce(), "cpu": v.num("cpu"), "ram": v.integer("ram"), "disk": v.integer("disk"), "image": v.str("image"), "key": key, "username": user, "password_login": pw != ""}
		if key == "" {
			vm["key"] = nil
		} else {
			a.exec("INSERT OR REPLACE INTO keys VALUES(?,?)", key, pub)
		}
		a.insert(vm)
		a.enqueue(vm, "create", func(a *agent) { a.provision(vm, pw, pub, "", false) })
		return vm.str("uid")
	}
	uid := strings.Split(path, "/")[3]
	ensure((body.str("action") == "clone") == strings.HasSuffix(path, "/clone"), "Invalid route")
	return a.action(uid, body, daily)
}
func (a *agent) one(uid string) row {
	rows := a.query("SELECT * FROM vm WHERE uid=?", uid)
	ensure(len(rows) == 1 && uidRE.MatchString(uid) && keyName.MatchString(rows[0].str("name")), "Unknown instance")
	return rows[0]
}
func (a *agent) action(uid string, b row, daily bool) string {
	op, target := b.str("action"), b.str("target")
	if op == "recover" || op == "recover-new" {
		return a.recoverVM(uid, b)
	}
	v := a.one(uid)
	n := v.str("name")
	ensure(b.str("confirm") == n && (v["stage"] == "Ready" || op == "delete" && v["stage"] == "Failed"), "Confirm an available VM")
	stopped := a.stats[uid]["status"] == "Stopped"
	switch op {
	case "start", "restart", "force", "stop", "delete":
	case "clone", "rename":
		ensure(keyName.MatchString(target) && len(a.query("SELECT uid FROM vm WHERE name=?", target)) == 0, "Choose an unused name")
		if op == "rename" {
			ensure(a.stats[uid]["status"] == "Running", "Start VM before renaming")
		}
		if op == "clone" {
			ensure(stopped && len(a.query("SELECT name FROM volumes WHERE uid=?", uid)) == 0, "Stop VM and detach extra disks")
			a.validate(v, nil, 0)
			child := maps.Clone(v)
			child["uid"] = nonce()
			child["name"] = target
			child["extra"] = 0
			child["node"] = ""
			a.insert(child)
			a.stage(v, "Cloning")
			a.enqueue(child, "clone", func(a *agent) {
				defer a.stage(v, "Ready")
				if guard(func() { a.owned(v, true) }) != nil {
					a.stage(child, "Clone needs review")
					return
				}
				a.provision(child, "", "", n, false)
			})
			return child.str("uid")
		}
	case "schedule", "export":
		if b["folder"] != nil {
			ensure(folderRE.MatchString(b.str("folder")), "Invalid folder")
		}
		if op == "schedule" {
			days := b.integer("retention")
			_, ok := b["daily"].(bool)
			ensure(ok && days >= 0 && days <= 3650 && b.num("retention") == float64(days) && (days == 0 || b["daily"] == false || b["confirm_retention"] == true), "Confirm backup retention")
		} else {
			a.reserve(v, 2*v.integer("disk"))
		}
	case "resize", "disk", "snapshot", "discard", "restore", "reinstall":
		ensure(stopped, "Stop the VM first")
		switch op {
		case "resize":
			ensure(v["snaps"] == "[]", "Remove snapshots before resizing")
			size := b.object("size")
			ensure(size != nil, "Missing size")
			size["image"] = v["image"]
			a.validate(size, v, 0)
			a.exec("UPDATE vm SET cpu=max(cpu,?),ram=max(ram,?),disk=max(disk,?) WHERE uid=?", size.num("cpu"), size.integer("ram"), size.integer("disk"), uid)
		case "disk":
			ensure(b.integer("gb") >= 1 && b.integer("gb") <= 1000, "Invalid disk")
			a.reserve(v, b.integer("gb"))
		case "reinstall":
			ensure(images[b.str("image")] != "" && v["snaps"] == "[]" && (b.str("password") == "" && v.integer("password_login") == 0 || validPassword(b.str("password")) && v.integer("password_login") == 1), "Check OS, password and snapshots")
			size := maps.Clone(v)
			size["image"] = b["image"]
			a.validate(size, v, 0)
		default:
			var snaps []string
			must(json.Unmarshal([]byte(v.str("snaps")), &snaps))
			ensure(keyName.MatchString(target) && slices.Contains(snaps, target) == (op != "snapshot"), "Invalid snapshot")
			if op == "snapshot" {
				a.reserve(v, v.integer("disk"))
			}
		}
	default:
		panic(refusal("Unknown operation"))
	}
	a.stage(v, op)
	a.enqueue(v, op, func(a *agent) { a.operate(v, b, daily) })
	return uid
}
func (a *agent) reserve(v row, gb int) {
	ensure(float64(gb) <= a.available(a.reservations())["free"].([]float64)[2], "Insufficient storage")
	a.exec("UPDATE vm SET extra=extra+? WHERE uid=?", gb, v["uid"])
}
func (a *agent) console(w http.ResponseWriter, r *http.Request, uid string) {
	v := a.one(uid)
	ensure(v["stage"] == "Ready", "Instance unavailable")
	a.owned(v, false)
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(8192)
	cmd := exec.Command("incus", "--project", "dumbstack", "console", v.str("name"))
	term, err := pty.Start(cmd)
	if err != nil {
		return
	}
	defer func() { term.Close(); cmd.Process.Kill(); cmd.Wait() }()
	a.log(v.str("name") + " · Opened console")
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		defer cancel()
		buf := make([]byte, 16384)
		for {
			n, err := term.Read(buf)
			if err != nil || ws.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				return
			}
		}
	}()
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil || kind != websocket.MessageText {
			return
		}
		if _, err = term.Write(data); err != nil {
			return
		}
	}
}
func listenAgent() (net.Listener, error) {
	if ip := os.Getenv("DUMBSTACK_AGENT_IP"); ip != "" {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !netip.MustParsePrefix("100.64.0.0/10").Contains(addr) {
			return nil, errors.New("invalid bind address")
		}
		dir := os.Getenv("CREDENTIALS_DIRECTORY")
		ca, err := os.ReadFile(filepath.Join(dir, "portal.crt"))
		pool := x509.NewCertPool()
		if err != nil || !pool.AppendCertsFromPEM(ca) {
			return nil, errors.New("missing peer trust")
		}
		pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "laptop.crt"), filepath.Join(dir, "laptop.key"))
		if err != nil {
			return nil, err
		}
		return tls.Listen("tcp4", ip+":19443", &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, Certificates: []tls.Certificate{pair}})
	}
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("systemd socket required")
	}
	f := os.NewFile(3, "helper")
	defer f.Close()
	l, err := net.FileListener(f)
	if err == nil && l.Addr().Network() != "unix" {
		l.Close()
		return nil, errors.New("Unix socket required")
	}
	return l, err
}
func startAgent() {
	ensure(os.Geteuid() != 0, "Agent requires its own service user")
	armed := os.Getenv("ARMED") == "yes"
	if armed {
		agentPreflight()
	}
	l, err := listenAgent()
	must(err)
	a := newAgent(os.Getenv("STATE_DIRECTORY"), armed)
	if armed {
		a.checkOwnership(instances())
	}
	go a.worker()
	go a.monitor()
	srv := http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	must(srv.Serve(l))
}
