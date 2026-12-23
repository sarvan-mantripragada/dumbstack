package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"github.com/coder/websocket"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	consoleRoute  = regexp.MustCompile("^/console/[a-f0-9]{32}$")
	vmRoute       = regexp.MustCompile("^/api/vm(/[a-f0-9]{32}(/clone)?)?$")
	downloadRoute = regexp.MustCompile("^/api/backup/[a-z][a-z0-9-]{1,30}-[0-9]+[.]tar[.]gz$")
)

type activity struct {
	At    int64  `json:"at"`
	Event string `json:"event"`
}

type backend struct {
	base     string
	client   *http.Client
	mu       sync.Mutex
	cached   []byte
	expires  time.Time
	revision uint64
	active   chan struct{}
}

func newBackend(base string, t *http.Transport) *backend {
	t.IdleConnTimeout = 60 * time.Second
	t.ResponseHeaderTimeout = 25 * time.Second
	return &backend{active: make(chan struct{}, 8), base: base, client: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("unexpected redirect") }}}
}
func backends(dir string) (map[string]*backend, error) {
	socket := os.Getenv("DUMBSTACK_SOCKET")
	if !filepath.IsAbs(socket) {
		return nil, errors.New("missing helper socket")
	}
	dial := net.Dialer{Timeout: 3 * time.Second}
	hosts := map[string]*backend{"server": newBackend("http://local", &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dial.DialContext(ctx, "unix", socket) }})}
	if ip := os.Getenv("DUMBSTACK_LAPTOP_IP"); ip != "" {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !netip.MustParsePrefix("100.64.0.0/10").Contains(addr) {
			return nil, errors.New("invalid laptop address")
		}
		cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "portal.crt"), filepath.Join(dir, "portal.key"))
		if err != nil {
			return nil, err
		}
		trust, err := os.ReadFile(filepath.Join(dir, "laptop.crt"))
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(trust) {
			return nil, errors.New("invalid peer certificate")
		}
		hosts["laptop"] = newBackend("https://"+ip+":19443", &http.Transport{DialContext: dial.DialContext, TLSHandshakeTimeout: 4 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{cert}}})
	}
	return hosts, nil
}
func (p *portal) enrich(data []byte) ([]byte, error) {
	var state map[string]json.RawMessage
	var events []activity
	if json.Unmarshal(data, &state) != nil || json.Unmarshal(state["events"], &events) != nil {
		return nil, errors.New("invalid state")
	}
	keys := []map[string]string{}
	rows, err := p.db.Query("SELECT name FROM keys ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		keys = append(keys, map[string]string{"name": name})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	logs, err := p.db.Query("SELECT at,event FROM log ORDER BY rowid DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer logs.Close()
	for logs.Next() {
		var row activity
		if err = logs.Scan(&row.At, &row.Event); err != nil {
			return nil, err
		}
		events = append(events, row)
	}
	if err = logs.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At > events[j].At })
	state["events"], _ = json.Marshal(events[:min(len(events), 100)])
	state["keys"], _ = json.Marshal(keys)
	return json.Marshal(state)
}
func (p *portal) forward(w http.ResponseWriter, r *http.Request, data []byte, b *backend) {
	path := r.URL.Path
	state := r.Method == "GET" && path == "/api/state"
	download := r.Method == "GET" && downloadRoute.MatchString(path)
	if !state && !download && !(r.Method == "POST" && vmRoute.MatchString(path)) {
		reject(w, 404, "Unknown operation")
		return
	}
	if r.Method == "POST" {
		var spec map[string]any
		if json.Unmarshal(data, &spec) != nil || spec == nil {
			reject(w, 400, "Expected JSON object")
			return
		}
		if path == "/api/vm" {
			var public *string
			if key := spec["key"]; key != nil && key != "" {
				name, ok := key.(string)
				if !ok || !keyName.MatchString(name) || p.db.QueryRow("SELECT public FROM keys WHERE name=?", name).Scan(&public) != nil {
					reject(w, 400, "Select an SSH key")
					return
				}
			} else {
				spec["key"] = nil
			}
			data, _ = json.Marshal(map[string]any{"spec": spec, "public": public})
		}
		defer func() { b.mu.Lock(); b.cached = nil; b.revision++; b.mu.Unlock() }()
	}
	ctx := r.Context()
	if !download {
		timeout := 25 * time.Second
		if state {
			timeout = 4 * time.Second
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	w.Header().Set("Content-Type", "application/json")
	if state {
		raw, err := p.snapshot(ctx, b)
		if err != nil {
			reject(w, 503, "State unavailable")
			return
		}
		w.Header().Set("X-Dumbstack-Watch", "1")
		w.Write(raw)
		return
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, b.base+path, bytes.NewReader(data))
	if err != nil {
		reject(w, 400, "Invalid request")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		reject(w, 503, "VM service unavailable")
		return
	}
	defer res.Body.Close()
	if download {
		if res.StatusCode != 200 {
			reject(w, 404, "Backup unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(path))
		if res.Header.Get("Content-Length") != "" {
			w.Header().Set("Content-Length", res.Header.Get("Content-Length"))
		}
		if _, err := io.Copy(w, res.Body); err != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil || !json.Valid(raw) {
		reject(w, 503, "Invalid host response")
		return
	}
	w.WriteHeader(res.StatusCode)
	w.Write(raw)
}

// Coalesce simultaneous reads per host. Never hold the lock during browser writes.
func (p *portal) snapshot(ctx context.Context, b *backend) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cached == nil || time.Now().After(b.expires) {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", b.base+"/api/state", nil)
		if err != nil {
			return nil, err
		}
		res, err := b.client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, errors.New("host unavailable")
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
		if err != nil || !json.Valid(raw) {
			return nil, errors.New("invalid state")
		}
		b.cached = raw
		b.expires = time.Now().Add(time.Second)
	}
	return p.enrich(b.cached)
}

// A visible page receives changes only. Idle hosts sample every ten seconds.
// Closing the page, changing hosts or losing the session ends the subscription.
func (p *portal) watch(w http.ResponseWriter, r *http.Request, b *backend, token string) {
	select {
	case b.active <- struct{}{}:
		defer func() { <-b.active }()
	default:
		reject(w, 429, "Too many open dashboards")
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := conn.CloseRead(r.Context())
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var last []byte
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	var version uint64
	next := time.Now()
	for {
		if !p.valid(token) {
			return
		}
		b.mu.Lock()
		changed := version != b.revision
		version = b.revision
		b.mu.Unlock()
		if changed || !time.Now().Before(next) {
			raw, err := p.snapshot(ctx, b)
			if err != nil || !p.valid(token) {
				return
			}
			if !bytes.Equal(last, raw) {
				send, cancel := context.WithTimeout(ctx, 5*time.Second)
				err = conn.Write(send, websocket.MessageText, raw)
				cancel()
				if err != nil {
					return
				}
				last = raw
			}
			var data struct{ VMs []struct{ Stage string } }
			if json.Unmarshal(raw, &data) != nil {
				return
			}
			delay := 9 * time.Second
			for _, v := range data.VMs {
				if v.Stage != "Ready" && v.Stage != "Failed" && !strings.Contains(v.Stage, "review") {
					delay = time.Second
					break
				}
			}
			next = time.Now().Add(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-ping.C:
			pingCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			stop()
			if err != nil {
				return
			}
		}
	}
}
func (p *portal) relay(w http.ResponseWriter, r *http.Request, b *backend, token string) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	dial, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	target := "ws" + strings.TrimPrefix(b.base, "http") + r.URL.Path
	host, _, err := websocket.Dial(dial, target, &websocket.DialOptions{HTTPClient: b.client})
	if err != nil {
		reject(w, 503, "Console unavailable")
		return
	}
	defer host.CloseNow()
	browser, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer browser.CloseNow()
	browser.SetReadLimit(8192)
	host.SetReadLimit(32768)
	pump := func(src, dst *websocket.Conn, kind websocket.MessageType) {
		defer cancel()
		for {
			t, msg, err := src.Read(ctx)
			if err != nil || t != kind || !p.valid(token) || dst.Write(ctx, t, msg) != nil {
				return
			}
		}
	}
	go pump(browser, host, websocket.MessageText)
	go pump(host, browser, websocket.MessageBinary)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if !p.valid(token) {
				return
			}
		}
	}
}
