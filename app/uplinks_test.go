package main

import (
	"net/netip"
	"strings"
	"testing"
)

func TestDualRoutes(t *testing.T) {
	wifi := row{"dst": "default", "dev": "wlp4s0", "metric": 600}
	eth := row{"dst": "default", "dev": "enp0s31f6", "metric": 100}
	physical := func(name string) bool { return name == "wlp4s0" || name == "enp0s31f6" }
	for _, routes := range [][]row{{eth, wifi}, {wifi, eth, wifi}} {
		names := hostUplinks(routes, physical)
		guard := guestGuard(names)
		if strings.Join(names, ",") != "enp0s31f6,wlp4s0" || strings.Count(guard, `{ "enp0s31f6", "wlp4s0" }`) != 2 || strings.Contains(guard, "{{") || !strings.Contains(guard, "ip daddr @blocked4 counter drop") {
			t.Fatal(guard)
		}
	}
	if guestGuard(hostUplinks([]row{wifi, wifi}, physical)) != strings.ReplaceAll(bundled("dumbstack.nft"), "{{UPLINK}}", "wlp4s0") {
		t.Fatal("single NIC regression")
	}
	for _, bad := range []row{{"dst": "default", "dev": "tailscale0"}, {"dst": "default", "dev": "docker0"}, {"dst": "default", "dev": "bad*"}, {"dst": "default", "dev": "lo"}, {"dst": "172.31.255.0/24"}, {"dst": "default", "nexthops": []string{"eth0"}}} {
		if guard(func() { hostUplinks([]row{wifi, bad}, physical) }) == nil {
			t.Fatal(bad)
		}
	}
}
func TestPickLAN(t *testing.T) {
	names := []string{"eth0", "wlan0"}
	ips := []netip.Prefix{netip.MustParsePrefix("192.168.0.4/24"), netip.MustParsePrefix("192.168.0.5/24")}
	var out strings.Builder
	if pickLAN(strings.NewReader("2\n"), &out, names, ips) != 1 || !strings.Contains(out.String(), "wlan0") {
		t.Fatal(out.String())
	}
	for _, s := range []string{"", "0", "3", "1 2"} {
		if guard(func() { pickLAN(strings.NewReader(s), &out, names, ips) }) == nil {
			t.Fatal(s)
		}
	}
}

func TestExpandLocalGuard(t *testing.T) {
	routes := []row{{"dst": "default", "dev": "wifi0"}, {"dst": "default", "dev": "eth0"}}
	physical := func(string) bool { return true }
	old := "DUMBSTACK_UPLINKS=wifi0\n"
	rules := guestGuard([]string{"wifi0"})
	saved, updated := expandedGuard(old, rules, routes, physical)
	if saved != "DUMBSTACK_UPLINKS=eth0,wifi0\n" || updated != guestGuard([]string{"eth0", "wifi0"}) {
		t.Fatal(saved)
	}
	if guard(func() { expandedGuard(old, rules+"# custom", routes, physical) }) == nil {
		t.Fatal("custom rules replaced")
	}
	if guard(func() { expandedGuard(old, rules, routes[1:], physical) }) == nil {
		t.Fatal("adapter removed")
	}
}
