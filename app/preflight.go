package main

import (
	"encoding/json"
	"net/netip"
	"os/exec"
	"regexp"
	"strings"
)

func portalIdentity() (string, string) {
	_, err := exec.LookPath("tailscale")
	ensure(err == nil, "Install the Tailscale client on this host and sign in before setup.")
	return inspectIdentity(func(args ...string) (string, error) { return commandOutput(10, "", "tailscale", args...) })
}

func inspectIdentity(run func(...string) (string, error)) (string, string) {
	raw, err := run("status", "--json")
	ensure(err == nil, "Cannot read Tailscale client status. Check systemctl is-active tailscaled and run tailscale status locally.")
	type profile struct{ LoginName string }
	var s struct {
		BackendState   string
		CurrentTailnet *struct{ MagicDNSEnabled *bool }
		Self           struct {
			DNSName      string
			Tags         []string
			UserID       json.Number
			TailscaleIPs []string
		}
		User map[string]profile
	}
	ensure(json.Unmarshal([]byte(raw), &s) == nil, "Unexpected Tailscale client status format. Check the installed Tailscale client version.")
	switch s.BackendState {
	case "Running":
	case "NeedsLogin", "NoState":
		panic(refusal("The Tailscale client needs a login. Sign in on this host and retry."))
	case "NeedsMachineAuth":
		panic(refusal("Device approval pending. Ask your tailnet administrator to approve this host."))
	case "Stopped":
		panic(refusal("The Tailscale client is stopped. Connect this host to its tailnet and retry."))
	default:
		panic(refusal("The Tailscale client is not ready. Check tailscale status on this host and retry."))
	}
	const tagged = "This device is tagged. Setup requires a user-owned host running the Tailscale client to identify the portal administrator."
	ensure(len(s.Self.Tags) == 0, tagged)
	if t := s.CurrentTailnet; t != nil && t.MagicDNSEnabled != nil {
		ensure(*t.MagicDNSEnabled, "MagicDNS is disabled. Ask your tailnet administrator to review DNS settings.")
	}
	host := strings.ToLower(strings.TrimSuffix(s.Self.DNSName, "."))
	ensure(regexp.MustCompile("^[a-z0-9-]+[.][a-z0-9.-]+[.]ts[.]net$").MatchString(host), "Missing or incompatible portal hostname. Check this device’s MagicDNS name ending in .ts.net.")
	login := ""
	if id := s.Self.UserID.String(); id != "" && id != "0" {
		login = s.User[id].LoginName
	}
	if login == "" {
		for _, ip := range s.Self.TailscaleIPs {
			addr, e := netip.ParseAddr(ip)
			if e != nil || addr.Zone() != "" {
				continue
			}
			reply, e := run("whois", "--json", addr.String())
			var info struct {
				Node        *struct{ Tags []string }
				UserProfile profile
			}
			if e != nil || json.Unmarshal([]byte(reply), &info) != nil || info.Node == nil {
				continue
			}
			ensure(len(info.Node.Tags) == 0, tagged)
			login = info.UserProfile.LoginName
			if login != "" {
				break
			}
		}
	}
	ensure(login != "", "Could not identify the device owner. Check that this host belongs to your personal account.")
	ensure(regexp.MustCompile("^[a-zA-Z0-9_+@.-]+$").MatchString(login), "Unsupported Tailscale client login format. Setup cannot safely save this administrator identity.")
	return host, login
}
