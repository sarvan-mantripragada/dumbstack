package main

import (
	"net/http"
	"net/netip"
	"strings"
)

// Use a separate port so an existing Serve target on 8787 cannot reach T1.
const localOrigin = "http://localhost:8788"
const localAddr = "127.0.0.1:8788"

func (p *portal) address() string {
	if p.lan.IsValid() {
		return lanAddress(p.lan)
	}
	if p.origin == localOrigin {
		return localAddr
	}
	return "127.0.0.1:8787"
}
func (p *portal) trustedRequest(r *http.Request) bool {
	if !p.lan.IsValid() && p.origin != localOrigin {
		return "https://"+r.Host == p.origin && len(r.Header.Values("Tailscale-User-Login")) == 1 && r.Header.Get("Tailscale-User-Login") == p.admin
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if p.lan.IsValid() {
		if err != nil || r.TLS == nil || !p.lan.Contains(peer.Addr()) || "https://"+r.Host != p.origin {
			return false
		}
	} else if err != nil || !peer.Addr().IsLoopback() || "http://"+r.Host != localOrigin {
		return false
	}
	for name := range r.Header {
		k := strings.ToLower(name)
		if k == "forwarded" || k == "x-real-ip" || strings.HasPrefix(k, "x-forwarded-") || strings.HasPrefix(k, "tailscale-") {
			return false
		}
	}
	return len(r.Header.Values("Origin")) == 0 || (len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == p.origin)
}
func hostEnvironment(access, host, login string) string {
	if access == "local" {
		return "DUMBSTACK_MODE=local\nORIGIN=" + localOrigin + "\nDUMBSTACK_HOST=local\n"
	}
	return "ADMIN_LOGIN=" + login + "\nORIGIN=https://" + host + "\nDUMBSTACK_HOST=" + strings.Split(host, ".")[0] + "\n"
}
