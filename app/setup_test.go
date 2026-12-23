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
func TestSetupTarget(t *testing.T) {
	for _, s := range []string{"-oProxyCommand=x", "server;false", "bad host", "../host"} {
		if sshAlias.MatchString(s) {
			t.Fatal("unsafe alias")
		}
	}
	if !sshAlias.MatchString("server") || stageDir.MatchString("/tmp/dumbstack.x;bad") {
		t.Fatal("staging")
	}
}
