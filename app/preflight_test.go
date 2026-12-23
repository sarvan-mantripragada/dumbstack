package main

import (
	"strings"
	"testing"
)

func TestPortalIdentity(t *testing.T) {
	const base = `{"BackendState":"Running","Self":{"DNSName":"PC.demo.ts.net.","UserID":9007199254740993,"TailscaleIPs":["100.64.0.7"]},"User":{"9007199254740993":{"LoginName":"me@example.org"}}}`
	for _, tc := range []struct{ status, who, reason string }{
		{base, "", ""},
		{strings.Replace(base, "User\"", "Other\"", 1), `{"Node":{},"UserProfile":{"LoginName":"me@example.org"}}`, ""},
		{strings.Replace(base, "User\"", "Other\"", 1), `{"Node":{"Tags":["tag:vm"]},"UserProfile":{"LoginName":"me@example.org"}}`, "tagged"},
		{strings.Replace(base, "Running", "NeedsLogin", 1), "", "login"},
		{strings.Replace(base, "Running", "NeedsMachineAuth", 1), "", "approval"},
		{strings.Replace(base, "demo.ts.net", "invalid", 1), "", "hostname"},
		{strings.Replace(base, "me@example.org", "bad name", 1), "", "format"},
		{strings.Replace(base, "UserID", "OtherID", 1), "", "owner"},
		{`{"BackendState":"Running","CurrentTailnet":{"MagicDNSEnabled":false}}`, "", "disabled"},
	} {
		failure := guard(func() {
			host, user := inspectIdentity(func(a ...string) (string, error) {
				switch strings.Join(a, " ") {
				case "status --json":
					return tc.status, nil
				case "whois --json 100.64.0.7":
					return tc.who, nil
				}
				t.Fatal("unexpected command")
				return "", nil
			})
			if host != "pc.demo.ts.net" || user != "me@example.org" {
				t.Fatal("wrong identity")
			}
		})
		if tc.reason == "" && failure == nil {
			continue
		}
		msg, ok := failure.(refusal)
		if !ok || tc.reason == "" || !strings.Contains(string(msg), tc.reason) {
			t.Errorf("expected %q, got %v", tc.reason, failure)
		}
	}
}
