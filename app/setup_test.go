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
				case strings.Contains(cmd, "apk info"):
					if mode == "tailscale" {
						return "openssh-server tailscale", nil
					}
					return "openssh-server", nil
				case strings.Contains(cmd, "dpkg-query"):
					return "openssh-server", nil
				case strings.Contains(cmd, "apk add") || strings.Contains(cmd, "apt-get") || strings.Contains(cmd, "tailscale.com/install.sh"):
					installer += cmd
					return "ok", nil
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

func TestDebianGuestStages(t *testing.T) {
	for _, missing := range []string{"", "openssh-server", "sudo", "openssh-server\nsudo"} {
		var calls []string
		step := ""
		setupDebianGuest(func(args ...string) string {
			cmd := strings.Join(args, " ")
			if strings.Contains(cmd, "dpkg-query") {
				return missing
			}
			calls = append(calls, step+" "+cmd)
			return "ok"
		}, func(s string) { step = s }, false, true)
		log := strings.Join(calls, "\n")
		if strings.Contains(log, "apt-get") != (missing != "") || strings.Contains(log, "tailscale") || !strings.Contains(log, "Starting SSH systemctl is-active ssh.service") || !strings.Contains(log, "Starting serial console systemctl is-active serial-getty@ttyS0.service") {
			t.Fatal(log)
		}
		if missing != "" && (!strings.Contains(log, "--no-install-recommends "+strings.Join(strings.Fields(missing), " ")) || !strings.Contains(log, "Acquire::ForceIPv4=true")) {
			t.Fatal(log)
		}
	}
}

func TestGuestPackageProbe(t *testing.T) {
	// Run the guest shell loop without contacting a package mirror.
	query := `dpkg-query() {
 case "$3" in
 openssh-server) echo 'install ok installed';;
 sudo) echo 'deinstall ok config-files';;
 curl) return 1;;
 ca-certificates) echo 'hold ok installed';;
 esac
 }
 `
	got, err := commandOutput(5, "", "sh", "-ec", query+missingPackages, "sh", "openssh-server", "sudo", "curl", "ca-certificates")
	if err != nil || got != "sudo\ncurl" {
		t.Fatalf("missing packages %q, error %v", got, err)
	}
}

func TestGuestSetupStopsAtFailure(t *testing.T) {
	for _, want := range []string{"Updating guest package lists", "Installing openssh-server", "Starting serial console", "Starting SSH", "Installing Tailscale"} {
		step := ""
		failure := guard(func() {
			setupDebianGuest(func(args ...string) string {
				if step == want {
					panic(refusal("failed"))
				}
				if step == "Checking guest packages" {
					return "openssh-server"
				}
				return "ok"
			}, func(s string) { step = s }, true, true)
		})
		if failure == nil || step != want {
			t.Fatalf("failure at %q, expected %q", step, want)
		}
	}
}
