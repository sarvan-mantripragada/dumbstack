package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/coder/websocket"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t testing.TB, handler http.HandlerFunc) *portal {
	t.Helper()
	d := t.TempDir()
	socket := filepath.Join(d, "helper.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: handler}
	go s.Serve(l)
	t.Cleanup(func() { s.Close() })
	salt := make([]byte, 16)
	digest, _ := pbkdf2.Key(sha256.New, "test-only", salt, 600000, 32)
	if err = os.WriteFile(filepath.Join(d, "admin"), []byte(fmt.Sprintf("%x:%x", salt, digest)), 0600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"DUMBSTACK_SOCKET": socket, "DUMBSTACK_LAPTOP_IP": "", "ORIGIN": "https://portal.test", "ADMIN_LOGIN": "tester", "STATE_DIRECTORY": d, "CREDENTIALS_DIRECTORY": d} {
		t.Setenv(k, v)
	}
	p, err := configure()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.db.Close() })
	return p
}
func request(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "https://portal.test"+path, strings.NewReader(body))
	r.Header.Set("Tailscale-User-Login", "tester")
	r.Header.Set("Origin", "https://portal.test")
	r.AddCookie(&http.Cookie{Name: cookie, Value: "fixture"})
	return r
}
func check(t testing.TB, p *portal, r *http.Request, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s expected %d got %d", r.URL.Path, code, w.Code)
	}
	return w
}
func TestPortal(t *testing.T) {
	p := fixture(t, nil)
	r := request("GET", "/", "")
	r.Header.Del("Tailscale-User-Login")
	check(t, p, r, 403)
	r = request("POST", "/api/login", "{}")
	r.Header.Set("Origin", "https://elsewhere")
	check(t, p, r, 403)
	w := check(t, p, request("GET", "/", ""), 200)
	if !strings.Contains(w.Body.String(), "/assets/index-") {
		t.Fatal("missing embedded UI")
	}
	check(t, p, request("GET", "/api/state", ""), 401)
	check(t, p, request("POST", "/api/login", strings.Repeat("x", 9000)), 413)
	check(t, p, request("POST", "/api/login", `{"password":"wrong"}`), 401)
	w = check(t, p, request("POST", "/api/login", `{"password":"test-only"}`), 200)
	c := w.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || !p.valid(c.Value) {
		t.Fatal("session")
	}
	r = request("POST", "/api/logout", "{}")
	r.Header.Del("Cookie")
	r.AddCookie(c)
	check(t, p, r, 200)
	if p.valid(c.Value) {
		t.Fatal("stale session")
	}
	for range 3 {
		check(t, p, request("POST", "/api/login", "{}"), 400)
	}
	check(t, p, request("POST", "/api/login", "{}"), 429)
}
func TestRoutes(t *testing.T) {
	var hits atomic.Int64
	p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Tailscale-User-Login") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected forwarding")
		}
		switch r.URL.Path {
		case "/api/state":
			hits.Add(1)
			io.WriteString(w, `{"events":[],"vms":[],"keys":[{"name":"host"}]}`)
		case "/api/vm":
			var data struct {
				Spec   map[string]any
				Public string
			}
			json.NewDecoder(r.Body).Decode(&data)
			if data.Spec["name"] != "demo" || !strings.HasPrefix(data.Public, "ssh-ed25519 ") {
				t.Error("key forwarding")
			}
			io.WriteString(w, `"ok"`)
		case "/api/backup/demo-1.tar.gz":
			io.WriteString(w, "archive")
		default:
			t.Error("unexpected route")
		}
	})
	p.session(httptest.NewRecorder(), "fixture")
	for path, code := range map[string]int{"/api/vm": 404, "/api/state?host=laptop": 503, "/api/state?host=server&host=laptop": 400, "/api/state?host=untrusted": 400, "/api/backup/../admin": 404, "/console/not-an-id": 404} {
		check(t, p, request("GET", path, ""), code)
	}
	check(t, p, request("POST", "/api/keys", `{"name":"dev","public":"invalid"}`), 400)
	check(t, p, request("POST", "/api/keys", `{"name":"dev","public":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`), 200)
	for range 2 {
		w := check(t, p, request("GET", "/api/state?host=server", ""), 200)
		if !strings.Contains(w.Body.String(), `"name":"dev"`) || strings.Contains(w.Body.String(), "ssh-ed25519") {
			t.Fatal("key listing")
		}
	}
	if hits.Load() != 1 {
		t.Fatal("cache")
	}
	check(t, p, request("POST", "/api/vm", `{"name":"demo","key":"dev"}`), 200)
	check(t, p, request("GET", "/api/state", ""), 200)
	if hits.Load() != 2 {
		t.Fatal("stale state")
	}
	check(t, p, request("DELETE", "/api/keys/dev", `{"action":"delete","confirm":"no"}`), 400)
	check(t, p, request("DELETE", "/api/keys/dev", `{"action":"delete","confirm":"dev"}`), 200)
	if check(t, p, request("GET", "/api/backup/demo-1.tar.gz", ""), 200).Body.String() != "archive" {
		t.Fatal("stream")
	}
}
func TestConsole(t *testing.T) {
	p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			_, msg, err := c.Read(r.Context())
			if err != nil {
				return
			}
			c.Write(r.Context(), websocket.MessageBinary, msg)
		}
	})
	p.session(httptest.NewRecorder(), "fixture")
	srv := httptest.NewServer(p)
	defer srv.Close()
	p.origin = "https://" + strings.TrimPrefix(srv.URL, "http://")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/console/"+strings.Repeat("a", 32), &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie + "=fixture"}, "Origin": {p.origin}, "Tailscale-User-Login": {"tester"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err = c.Write(ctx, websocket.MessageText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	typ, msg, err := c.Read(ctx)
	if err != nil || typ != websocket.MessageBinary || string(msg) != "hello" {
		t.Fatal("console relay", err)
	}
	p.session(httptest.NewRecorder(), "")
	_, _, err = c.Read(ctx)
	if err == nil || ctx.Err() != nil {
		t.Fatal("console session not revoked")
	}
}
func BenchmarkPortalState(b *testing.B) {
	p := fixture(b, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"events":[],"vms":[]}`) })
	p.session(httptest.NewRecorder(), "fixture")
	r := request("GET", "/api/state", "")
	b.ResetTimer()
	for range b.N {
		p.requests = nil
		check(b, p, r, 200)
	}
}

func TestWatch(t *testing.T) {
	var hits atomic.Int64
	p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			io.WriteString(w, "true")
			return
		}
		fmt.Fprintf(w, `{"events":[],"vms":[],"sample":%d}`, hits.Add(1))
	})
	srv := httptest.NewServer(p)
	defer srv.Close()
	p.origin = "https://" + strings.TrimPrefix(srv.URL, "http://")
	p.session(httptest.NewRecorder(), "fixture")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/watch?host=server", &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie + "=fixture"}, "Origin": {p.origin}, "Tailscale-User-Login": {"tester"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	for i := 1; i <= 2; i++ {
		_, msg, err := c.Read(ctx)
		if err != nil || !strings.Contains(string(msg), fmt.Sprintf(`"sample":%d`, i)) {
			t.Fatal("watch update", err)
		}
		if i == 1 {
			r := request("POST", "/api/vm", "{}")
			r.Host = srv.Listener.Addr().String()
			r.Header.Set("Origin", p.origin)
			check(t, p, r, 200)
		}
	}
	p.session(httptest.NewRecorder(), "")
	_, _, err = c.Read(ctx)
	if err == nil || ctx.Err() != nil {
		t.Fatal("watch not revoked")
	}
}

func TestParallelHostReads(t *testing.T) {
	var hits atomic.Int64
	p := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(10 * time.Millisecond)
		io.WriteString(w, `{"events":[],"vms":[],"server":"local"}`)
	})
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"events":[],"vms":[],"server":"remote"}`)
	}))
	defer remote.Close()
	p.hosts["laptop"] = newBackend(remote.URL, &http.Transport{})
	p.session(httptest.NewRecorder(), "fixture")
	results := make(chan bool, 16)
	for i := range 16 {
		go func() {
			host, expected := "server", "local"
			if i%2 == 0 {
				host, expected = "laptop", "remote"
			}
			w := httptest.NewRecorder()
			p.ServeHTTP(w, request("GET", "/api/state?host="+host, ""))
			results <- w.Code == 200 && strings.Contains(w.Body.String(), expected)
		}()
	}
	for range 16 {
		if !<-results {
			t.Error("host isolation")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("got %d local helper requests", hits.Load())
	}
}

func TestCommand(t *testing.T) {
	for _, tt := range []struct {
		args  []string
		serve bool
		code  int
	}{
		{nil, true, 0}, {[]string{"serve"}, true, 0}, {[]string{"install"}, false, 2}, {[]string{"--help"}, false, 0}, {[]string{"other"}, false, 2}, {[]string{"serve", "install"}, false, 2},
	} {
		var out strings.Builder
		serve, code := command(tt.args, &out)
		if serve != tt.serve || code != tt.code || (!serve && out.Len() == 0) {
			t.Errorf("unexpected command result for %v", tt.args)
		}
	}
}
