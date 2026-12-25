package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupAccess(t *testing.T) {
	for _, mode := range []string{"console", "local", "lan", "tailscale"} {
		t.Setenv("DUMBSTACK_GUEST_ACCESS", mode)
		unit := helperConfig(bundled("systemd/dumbstack-helper.service"), mode)
		if strings.Contains(unit, "LoadCredential=") != (mode == "tailscale") || !strings.Contains(unit, "DUMBSTACK_GUEST_ACCESS="+mode) {
			t.Fatal("credentials", mode)
		}
		for image := range images {
			a := testAgent(t)
			installer := ""
			a.run = func(input string, args ...string) (string, error) {
				cmd := strings.Join(args, " ")
				switch {
				case strings.Contains(cmd, "cat /run/dumbstack-cloud-init"):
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

func TestPreviousLayout(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"opt/dumbstack-managed/native", "etc/systemd/system/dumbstack-guard.service", "opt/legacy-managed/native"} {
		path := filepath.Join(root, file)
		must(os.MkdirAll(filepath.Dir(path), 0755))
		must(os.WriteFile(path, []byte("v1"), 0600))
	}
	if previousLayout(root) {
		t.Fatal("current or unrelated layout blocked")
	}
	must(os.WriteFile(filepath.Join(root, "etc/systemd/system/legacy-guard.service"), nil, 0600))
	if !previousLayout(root) {
		t.Fatal("previous installation missed")
	}
}

func TestSetupProgress(t *testing.T) {
	for _, live := range []bool{false, true} {
		var out strings.Builder
		p := setupProgress{out: &out, live: live}
		p.step("Checking host")
		p.step("Starting services")
		p.finish()
		p.finish()
		sep := "\n"
		if live {
			sep = "\r\033[2K"
		}
		if got := out.String(); got != "  Setting up > Checking host"+sep+"  Setting up > Starting services\n" {
			t.Fatalf("%q", got)
		}
	}
}
