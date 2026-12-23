package main

import (
	"strings"
	"testing"
)

func TestSetupAccess(t *testing.T) {
	for _, mode := range []string{"console", "local", "lan", "tailscale"} {
		t.Setenv("DUMBSTACK_GUEST_ACCESS", mode)
		unit := helperConfig(bundled("systemd/mynode-helper.service"), mode)
		if strings.Contains(unit, "LoadCredential=") != (mode == "tailscale") || !strings.Contains(unit, "DUMBSTACK_GUEST_ACCESS="+mode) {
			t.Fatal("credentials", mode)
		}
		for image := range images {
			a := testAgent(t)
			installer := ""
			a.run = func(input string, args ...string) (string, error) {
				cmd := strings.Join(args, " ")
				switch {
				case strings.Contains(cmd, "cat /run/mynode-cloud-init"):
					return "configured", nil
				case strings.Contains(cmd, "/usr/sbin/sshd -T"):
					return "passwordauthentication no\npermitrootlogin no\nkbdinteractiveauthentication no", nil
				case strings.Contains(cmd, "apk add") || strings.Contains(cmd, "apt-get"):
					installer = cmd
				}
				return "", nil
			}
			a.setupGuest(row{"name": "demo", "username": "clouduser", "image": image}, "", false, func(string) {})
			if installer == "" || strings.Contains(installer, "tailscale") != (mode == "tailscale") {
				t.Fatal(image, mode)
			}
		}
	}
}
func TestRolePrompt(t *testing.T) {
	for _, answer := range []string{"1", "server", "2", "Client", "invalid\n2"} {
		var out strings.Builder
		server := serverRole(strings.NewReader(answer+"\n"), &out)
		if server != (answer == "1" || answer == "server") || strings.Count(out.String(), "?") != 1 {
			t.Fatal(answer)
		}
	}
	if guard(func() { serverRole(strings.NewReader("q\n"), &strings.Builder{}) }) == nil {
		t.Fatal("cancel ignored")
	}
	if !strings.Contains(clientInfo("lan"), "9443") || !strings.Contains(clientInfo("tailscale"), ".ts.net") {
		t.Fatal("incorrect connection instructions")
	}
}
