package main

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestLAN(t *testing.T) {
	for _, s := range []string{"0.0.0.0/0", "10.0.0.1/8", "203.0.113.5/24", "100.64.0.2/24", "172.31.255.2/24", "fd00::1/64"} {
		if validLAN(netip.MustParsePrefix(s)) {
			t.Fatal(s)
		}
	}
	prefix := netip.MustParsePrefix("192.168.10.3/24")
	cert, key, _ := lanCertificate(prefix.Addr())
	pair, e := tls.X509KeyPair(cert, key)
	if e != nil {
		t.Fatal(e)
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil || leaf.VerifyHostname("192.168.10.3") != nil || leaf.VerifyHostname("192.168.10.4") == nil {
		t.Fatal("IP SAN")
	}
	fixture(t, nil)
	origin := "https://192.168.10.3:9443"
	t.Setenv("ADMIN_LOGIN", "")
	t.Setenv("DUMBSTACK_MODE", "lan")
	t.Setenv("DUMBSTACK_LAN", prefix.String())
	t.Setenv("ORIGIN", origin)
	p, e := configure()
	if e != nil {
		t.Fatal(e)
	}
	defer p.db.Close()
	if p.address() != lanAddress(prefix) {
		t.Fatal("wrong listener")
	}
	for _, tc := range []struct {
		ip, source string
		code       int
	}{
		{"192.168.10.5", origin, 200}, {"192.168.11.5", origin, 403}, {"127.0.0.1", origin, 403}, {"192.168.10.5", "https://bad.test", 403},
	} {
		r := httptest.NewRequest("POST", origin+"/api/login", strings.NewReader(`{"password":"test-only"}`))
		r.RemoteAddr = tc.ip + ":3000"
		r.Header.Set("Origin", tc.source)
		check(t, p, r, tc.code)
	}
	r := httptest.NewRequest("GET", origin+"/api/state", nil)
	r.RemoteAddr = "192.168.10.2:3000"
	check(t, p, r, 401)
	r.Header.Set("X-Forwarded-For", "192.168.10.9")
	check(t, p, r, 403)
	r.Header.Del("X-Forwarded-For")
	r.TLS = nil
	check(t, p, r, 403)
}

func TestLANListenerTLS(t *testing.T) {
	// Isolate the listener on ephemeral loopback ports. Production config rejects loopback.
	cert, key, _ := lanCertificate(netip.MustParseAddr("127.0.0.1"))
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(cert)
	for _, cidr := range []string{"127.0.0.0/8", "192.168.1.0/24"} {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		s := &http.Server{TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}
		go s.ServeTLS(lanListener{l, netip.MustParsePrefix(cidr)}, "", "")
		defer s.Close()
		client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
		res, e := client.Get("https://" + l.Addr().String())
		if res != nil {
			res.Body.Close()
		}
		if cidr == "127.0.0.0/8" {
			if e != nil || res.StatusCode != 204 {
				t.Fatal("trusted TLS handshake failed", e)
			}
		} else if e == nil {
			t.Fatal("foreign peer accepted")
		}
	}
}
