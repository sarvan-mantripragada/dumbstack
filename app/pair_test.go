package main

import (
	"context"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPairingLimits(t *testing.T) {
	p := newPairing()
	if strings.Count(p.code, "-") < 2 || !p.claim("a", p.code) || p.claim("b", p.code) {
		t.Fatal("single use")
	}
	p = newPairing()
	p.expires = time.Now().Add(-time.Second)
	if p.claim("a", p.code) {
		t.Fatal("expired")
	}
	p = newPairing()
	for range 3 {
		p.claim("a", "bad")
	}
	if p.claim("a", p.code) {
		t.Fatal("per source limit")
	}
	p.claim("b", "bad")
	p.claim("c", "bad")
	if p.claim("d", p.code) {
		t.Fatal("global limit")
	}
}
func TestPairingPins(t *testing.T) {
	d := t.TempDir()
	cert := identity(d)
	peer := identity(t.TempDir())
	pin := fingerprint(cert.Certificate[0])
	other := fingerprint(peer.Certificate[0])
	if pin != fingerprint(identity(d).Certificate[0]) {
		t.Fatal("persistent pin")
	}
	check := func(expected string) bool {
		a, b := net.Pipe()
		defer a.Close()
		defer b.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		results := make(chan error, 1)
		go func() { results <- tls.Server(a, meshTLS(d, cert)).HandshakeContext(ctx) }()
		err := tls.Client(b, clientTLS(expected, peer)).HandshakeContext(ctx)
		return err == nil && <-results == nil
	}
	if check(pin) {
		t.Fatal("unapproved")
	}
	path := filepath.Join(d, "ds-"+nonce()[:20])
	newFile(path, []byte(other+" 1"), 0600)
	if !check(pin) || check(other) {
		t.Fatal("pin check")
	}
	must(os.Rename(path, path+".revoked"))
	if check(pin) {
		t.Fatal("revoked")
	}
}

// Opt in only with a disposable, loopback-only Headscale fixture.
func TestIsolatedMesh(t *testing.T) {
	if os.Getenv("DUMB_TEST_HS") != "isolated" {
		t.Skip()
	}
	d, clientDir := t.TempDir(), t.TempDir()
	control := "https://127.0.0.1:39134"
	key, _ := headKey("1")
	gateway := meshUp(d, "gateway-"+nonce()[:8], control, key)
	defer gateway.Close()
	name := "ds-" + nonce()[:20]
	token, keyID := headKey("1")
	client := meshUp(clientDir, name, control, token)
	defer client.Close()
	cert, peer := identity(d), identity(clientDir)
	newFile(filepath.Join(d, name), []byte(fingerprint(peer.Certificate[0])+" "+keyID), 0600)
	l := meshListen(gateway, "18443")
	defer l.Close()
	go meshAccept(l, d, meshTLS(d, cert), func(c net.Conn) { c.Write([]byte{1}); var b [1]byte; c.Read(b[:]) })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ip, _ := gateway.TailscaleIPs()
	raw, e := client.Dial(ctx, "tcp", ip.String()+":18443")
	must(e)
	defer raw.Close()
	c := tls.Client(raw, clientTLS(fingerprint(cert.Certificate[0]), peer))
	c.SetDeadline(time.Now().Add(10 * time.Second))
	var b [1]byte
	_, e = c.Read(b[:])
	must(e)
	revokeDevice(d, name)
	c.SetDeadline(time.Now().Add(4 * time.Second))
	_, e = c.Read(b[:])
	if e == nil {
		t.Fatal("still connected")
	}
	if ne, ok := e.(net.Error); ok && ne.Timeout() {
		t.Fatal("revocation timeout")
	}
}
