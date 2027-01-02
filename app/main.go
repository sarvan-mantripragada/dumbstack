// dumbstack is the unprivileged web portal. Only the host helper touches Incus.
package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"dumbstack/web"
	"encoding/hex"
	"encoding/json"
	"errors"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/ssh"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type portal struct {
	db                 *sql.DB
	origin, admin      string
	lan                netip.Prefix
	salt, digest       []byte
	hosts              map[string]*backend
	mu                 sync.Mutex
	token              string
	until              time.Time
	requests, attempts []time.Time
	static             http.Handler
}

func command(args []string, out io.Writer) (serve bool, code int) {
	if len(args) == 0 || (len(args) == 1 && args[0] == "serve") {
		return true, 0
	}
	if len(args) == 1 {
		switch args[0] {
		case "help", "--help", "-h":
			io.WriteString(out, "sudo dumbstack portable    Run the standalone Local app in the foreground.\n")
			io.WriteString(out, "sudo dumbstack refresh-uplinks    Add active physical adapters for Local VM traffic.\n")
			io.WriteString(out, "sudo dumbstack uninstall    Remove the app and settings, keep VM data and backups.\nsudo dumbstack uninstall --all    Erase all Dumbstack VM data and backups after confirmation.\nsudo dumbstack status | start | stop | restart | reinstall    Manage background installations.\n")
			io.WriteString(out, "dumbstack mesh --help    Private device pairing.\ndumbstack serve    Start the portal with its systemd configuration and VM helper.\ndumbstack install [--plan]    Run setup or review packages.\ndumbstack-tailscale install --console    Use Tailscale only for the dashboard.\ndumbstack doctor [--json]    Review local diagnostics without uploading them.\ndumbstack check-host    Read-only helper compatibility check.\ndumbstack agent | quota    Managed services.\nsudo dumbstack update    Install the latest stable release.\ndumbstack update --check    Check for updates without installing.\nsudo ./dumbstack-EDITION update SHA256    Apply a verified local release.\n")
			return false, 0
		}
	}
	io.WriteString(out, "Unknown command. Run dumbstack --help.\n")
	return false, 2
}

func main() {
	if len(os.Args) == 1 && os.Getenv("STATE_DIRECTORY") == "" {
		if exe, err := os.Executable(); err == nil && exe == commandPath && edition == "local" {
			os.Args = append(os.Args, "portable")
		} else {
			os.Args = append(os.Args, "install")
		}
	}
	if len(os.Args) > 1 && nativeCommand(os.Args[1:]) {
		return
	}
	if serve, code := command(os.Args[1:], os.Stderr); !serve {
		os.Exit(code)
	}
	if os.Getenv("STATE_DIRECTORY") == "" || os.Getenv("CREDENTIALS_DIRECTORY") == "" {
		log.Fatal("Missing systemd service configuration. Run dumbstack --help for usage.")
	}
	if os.Geteuid() == 0 {
		log.Fatal("Run as the unprivileged portal service user")
	}
	p, err := configure()
	if err != nil {
		if errors.Is(err, errSchema) {
			log.Fatal(err)
		}
		log.Fatal("Cannot initialize portal. Check service configuration, credentials and state directory.")
	}
	defer p.db.Close()
	srv := http.Server{Addr: p.address(), Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768, ErrorLog: log.New(io.Discard, "", 0)}
	if p.lan.IsValid() {
		log.Fatal(serveLAN(&srv, p.lan))
	}
	if p.origin == localOrigin {
		log.Fatal(serveLocal(&srv))
	}
	log.Fatal(srv.ListenAndServe())
}
func configure() (*portal, error) {
	p := &portal{origin: os.Getenv("ORIGIN"), admin: os.Getenv("ADMIN_LOGIN")}
	dir := os.Getenv("STATE_DIRECTORY")
	credentials := os.Getenv("CREDENTIALS_DIRECTORY")
	u, err := url.Parse(p.origin)
	local := os.Getenv("DUMBSTACK_MODE") == "local"
	valid := local && p.origin == localOrigin && p.admin == "" && os.Getenv("DUMBSTACK_LAPTOP_IP") == "" || os.Getenv("DUMBSTACK_MODE") == "" && err == nil && u.Scheme == "https" && u.Host != "" && p.origin == "https://"+u.Host && p.admin != ""
	if os.Getenv("DUMBSTACK_MODE") == "lan" {
		p.lan, err = netip.ParsePrefix(os.Getenv("DUMBSTACK_LAN"))
		valid = err == nil && validLAN(p.lan) && p.origin == "https://"+lanAddress(p.lan) && p.admin == "" && os.Getenv("DUMBSTACK_LAPTOP_IP") == ""
	}
	if !valid || !filepath.IsAbs(dir) || !filepath.IsAbs(credentials) {
		return nil, errors.New("configuration")
	}
	hash, err := os.ReadFile(filepath.Join(credentials, "admin"))
	if err != nil {
		return nil, err
	}
	salt, digest, _ := strings.Cut(strings.TrimSpace(string(hash)), ":")
	p.salt, err = hex.DecodeString(salt)
	if err != nil || len(p.salt) < 16 {
		return nil, errors.New("salt")
	}
	p.digest, err = hex.DecodeString(digest)
	if err != nil || len(p.digest) != 32 {
		return nil, errors.New("digest")
	}
	p.hosts, err = backends(credentials)
	if err != nil {
		return nil, err
	}
	files, _ := fs.Sub(web.Files, "dist")
	p.static = http.FileServerFS(files)
	file := url.URL{Scheme: "file", Path: filepath.Join(dir, "cloud.db")}
	p.db, err = sql.Open("sqlite3", file.String()+"?_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	p.db.SetMaxOpenConns(1)
	err = migrate(p.db, dir, false)
	if err != nil {
		p.db.Close()
		return nil, err
	}
	return p, nil
}
func (p *portal) audit(event string) {
	if _, err := p.db.Exec("INSERT INTO log VALUES(unixepoch(),?)", event); err != nil {
		log.Print("Audit write failed")
	}
}
func send(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func reject(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"detail": msg})
}
func (p *portal) allow(login bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	q, n := &p.requests, 180
	if login {
		q, n = &p.attempts, 5
	}
	now := time.Now()
	for len(*q) > 0 && now.Sub((*q)[0]) >= time.Minute {
		*q = (*q)[1:]
	}
	if len(*q) >= n {
		return false
	}
	*q = append(*q, now)
	return true
}
func (p *portal) valid(token string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Now().Before(p.until) && token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(p.token)) == 1
}

const cookie = "__Host-session"

func (p *portal) session(w http.ResponseWriter, token string) {
	age := 28800
	if token == "" {
		age = -1
	}
	p.mu.Lock()
	p.token = token
	p.until = time.Now().Add(time.Duration(age) * time.Second)
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/", MaxAge: age})
}
func (p *portal) login(w http.ResponseWriter, body []byte) {
	if !p.allow(true) {
		reject(w, 429, "Too many attempts")
		return
	}
	var data struct{ Password string }
	if json.Unmarshal(body, &data) != nil || len([]rune(data.Password)) > 256 || data.Password == "" {
		reject(w, 400, "Invalid input")
		return
	}
	hash, err := pbkdf2.Key(sha256.New, data.Password, p.salt, 600000, 32)
	if err != nil || subtle.ConstantTimeCompare(hash, p.digest) != 1 {
		p.audit("Login denied")
		reject(w, 401, "Login denied")
		return
	}
	p.session(w, rand.Text()+rand.Text())
	p.audit("Administrator signed in")
	send(w, 200, true)
}

var keyName = regexp.MustCompile("^[a-z][a-z0-9-]{0,29}[a-z0-9]$")
var keyData = regexp.MustCompile("^(ssh-ed25519|ssh-rsa) [A-Za-z0-9+/=]{40,1000}[A-Za-z0-9+/=]{0,500}$")

func (p *portal) keys(w http.ResponseWriter, r *http.Request, body []byte) {
	var k struct{ Name, Public, Action, Confirm string }
	if json.Unmarshal(body, &k) != nil {
		reject(w, 400, "Invalid key")
		return
	}
	if r.Method == "POST" && r.URL.Path == "/api/keys" && keyName.MatchString(k.Name) && keyData.MatchString(k.Public) {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.Public))
		if err != nil || !strings.HasPrefix(k.Public, key.Type()+" ") {
			reject(w, 400, "Invalid public key")
			return
		}
		if _, err = p.db.Exec("INSERT INTO keys VALUES(?,?)", k.Name, k.Public); err != nil {
			reject(w, 409, "Unable to save key. Check the name.")
			return
		}
		p.audit("Added key " + k.Name)
	} else if r.Method == "DELETE" && keyName.MatchString(k.Confirm) && r.URL.Path == "/api/keys/"+k.Confirm && k.Action == "delete" {
		if _, err := p.db.Exec("DELETE FROM keys WHERE name=?", k.Confirm); err != nil {
			reject(w, 503, "Key unavailable")
			return
		}
		p.audit("Removed saved key " + k.Confirm)
	} else {
		reject(w, 400, "Check key and confirmation")
		return
	}
	send(w, 200, nil)
}
func (p *portal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
	path := r.URL.Path
	console := strings.HasPrefix(path, "/console/")
	watch := path == "/api/watch"
	if !p.trustedRequest(r) || ((r.Method != "GET" || console || watch) && (len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != p.origin)) {
		reject(w, 403, "Access denied")
		return
	}
	if r.Method == "GET" && (path == "/" || strings.HasPrefix(path, "/assets/") && filepath.Base(path) == strings.TrimPrefix(path, "/assets/") && filepath.Base(path) != "." && !strings.Contains(path, "..")) {
		if path != "/" {
			h.Set("Cache-Control", "private, max-age=3600")
		}
		if host := os.Getenv("DUMBSTACK_HOST"); path == "/" && regexp.MustCompile("^[a-z0-9-]{1,63}$").MatchString(host) {
			page, e := web.Files.ReadFile("dist/index.html")
			if e != nil {
				http.Error(w, "Unavailable", 503)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, strings.Replace(string(page), "<title>", `<meta name="dumbstack-host" content="`+host+`"><title>`, 1))
			return
		}
		p.static.ServeHTTP(w, r)
		return
	}
	if !p.allow(false) {
		reject(w, 429, "Too many requests")
		return
	}
	c, _ := r.Cookie(cookie)
	login := r.Method == "POST" && path == "/api/login"
	if !login && (c == nil || !p.valid(c.Value)) {
		reject(w, 401, "Sign in")
		return
	}
	var body []byte
	if r.Method != "GET" {
		if r.ContentLength < 0 || r.ContentLength > 8192 {
			reject(w, 413, "Invalid request length")
			return
		}
		var err error
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
		if err != nil {
			reject(w, 400, "Invalid body")
			return
		}
	}
	switch {
	case login:
		p.login(w, body)
	case r.Method == "POST" && path == "/api/logout":
		p.session(w, "")
		p.audit("Signed out")
		send(w, 200, nil)
	case strings.HasPrefix(path, "/api/keys"):
		p.keys(w, r, body)
	default:
		query, err := url.ParseQuery(r.URL.RawQuery)
		host := "server"
		if query.Has("host") {
			host = query.Get("host")
		}
		if err != nil || len(query["host"]) > 1 || (host != "server" && host != "laptop") {
			reject(w, 400, "Unknown host")
			return
		}
		b := p.hosts[host]
		if b == nil {
			reject(w, 503, "Host not configured")
			return
		}
		if watch && r.Method == "GET" {
			p.watch(w, r, b, c.Value)
			return
		}
		if console && r.Method == "GET" && consoleRoute.MatchString(path) {
			p.relay(w, r, b, c.Value)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		p.forward(w, r.WithContext(ctx), body, b)
	}
}
