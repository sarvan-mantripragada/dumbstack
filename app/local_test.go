package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalPortal(t *testing.T) {
	fixture(t, nil)
	t.Setenv("DUMBSTACK_MODE", "local")
	t.Setenv("ADMIN_LOGIN", "")
	t.Setenv("ORIGIN", localOrigin)
	p, e := configure()
	if e != nil {
		t.Fatal(e)
	}
	defer p.db.Close()
	if p.address() != localAddr || len(p.hosts) != 1 {
		t.Fatal("local listener or remote backend")
	}
	req := func(method, path string) *http.Request {
		r := httptest.NewRequest(method, localOrigin+path, strings.NewReader(`{"password":"test-only"}`))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", localOrigin)
		return r
	}
	check(t, p, req("GET", "/"), 200)
	check(t, p, req("GET", "/api/state"), 401)
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Host = "bad.example" },
		func(r *http.Request) { r.RemoteAddr = "192.0.2.1:1234" },
		func(r *http.Request) { r.Header.Set("X-Forwarded-For", "127.0.0.1") },
		func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "tester") },
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) { r.Header.Set("Origin", "http://localhost:3000") },
	} {
		for _, path := range []string{"/api/login", "/console/test", "/api/watch"} {
			method := "GET"
			if path == "/api/login" {
				method = "POST"
			}
			r := req(method, path)
			change(r)
			check(t, p, r, 403)
		}
	}
	w := check(t, p, req("POST", "/api/login"), 200)
	c := w.Result().Cookies()[0]
	r := req("POST", "/api/logout")
	r.AddCookie(c)
	check(t, p, r, 200)
	if p.valid(c.Value) {
		t.Fatal("stale cookie")
	}
	t.Setenv("ORIGIN", "http://0.0.0.0:8788")
	if _, err := configure(); err == nil {
		t.Fatal("public origin accepted")
	}
}
func TestLocalInstallConfig(t *testing.T) {
	env := hostEnvironment("local", "", "")
	unit := helperConfig(bundled("systemd/dumbstack-helper.service"), "local")
	if !strings.Contains(env, "ORIGIN="+localOrigin) || strings.Contains(env, "ADMIN_LOGIN") || strings.Contains(unit, "LoadCredential=") || !strings.Contains(unit, "DUMBSTACK_GUEST_ACCESS=local") {
		t.Fatal("local mode configuration")
	}
}

func TestLocalListeners(t *testing.T) {
	listeners, err := localListeners("0")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listeners {
		defer l.Close()
		if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
			t.Fatal(l.Addr())
		}
		go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !(&portal{origin: localOrigin}).trustedRequest(r) {
				w.WriteHeader(403)
			}
		}))
		req, _ := http.NewRequest("GET", "http://"+l.Addr().String(), nil)
		req.Host = "localhost:8788"
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(l.Addr(), res.Status)
		}
		t.Log(l.Addr())
	}
}
