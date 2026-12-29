package main

import (
	"strings"
	"testing"
	"time"
)

func TestImageReuse(t *testing.T) {
	const osName = "Debian 13"
	alias := images[osName]
	hash := strings.Repeat("a", 64)
	catalog := encode([]row{{"type": "virtual-machine", "architecture": "x86_64", "fingerprint": hash, "aliases": []row{{"name": alias}}}})
	for _, tc := range []struct {
		name, local    string
		expired, reuse bool
	}{
		{"hit", catalog, false, true}, {"removed", "[]", false, false}, {"invalid", "broken", false, false},
		{"changed", strings.ReplaceAll(catalog, hash, strings.Repeat("b", 64)), false, false},
		{"container", strings.ReplaceAll(catalog, "virtual-machine", "container"), false, false},
		{"wrong architecture", strings.ReplaceAll(catalog, "x86_64", "aarch64"), false, false},
		{"expired", catalog, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testAgent(t)
			remote := 0
			a.run = func(_ string, args ...string) (string, error) {
				if args[2] == "images:" {
					remote++
					return catalog, nil
				}
				if args[2] != hash {
					t.Fatal("unexpected lookup")
				}
				return tc.local, nil
			}
			if a.imageRef(osName) != "images:"+hash {
				t.Fatal("first lookup")
			}
			pin := a.pins[alias]
			if tc.expired {
				pin.until = time.Now().Add(-time.Minute)
				a.pins[alias] = pin
			}
			got := a.imageRef(osName)
			if tc.reuse {
				if got != hash || remote != 1 || a.pins[alias] != pin {
					t.Fatal("did not reuse exact image")
				}
			} else if got != "images:"+hash || remote != 2 {
				t.Fatal("did not refresh")
			}
		})
	}
}
func TestRejectInvalidRemote(t *testing.T) {
	for _, bad := range []string{"bad", "[]", `[{"type":"virtual-machine","architecture":"x86_64","aliases":[{"name":"debian/13/cloud"}],"fingerprint":"invalid"}]`} {
		a := testAgent(t)
		a.run = func(string, ...string) (string, error) { return bad, nil }
		if guard(func() { a.imageRef("Debian 13") }) == nil || len(a.pins) != 0 {
			t.Fatal("invalid remote cached")
		}
	}
}
func TestPackageDiagnostics(t *testing.T) {
	for output, want := range map[string]string{"Temporary failure resolving": "dns", "No space left on device": "space", "Could not get lock": "lock", "Could not connect": "network", "NO_PUBKEY": "trust", "Unable to locate package": "unavailable", "unclassified": "unknown"} {
		got, e := commandOutput(4, "", "sh", "-ec", script("packages"), "sh", "sh", "-c", `echo "sensitive-fixture $1" >&2; exit 1`, "sh", output)
		if e != nil || got != want {
			t.Fatalf("%s: %q %v", want, got, e)
		}
	}
	got, e := commandOutput(4, "", "sh", "-ec", script("packages"), "sh", "echo", "sensitive-fixture")
	if e != nil || got != "ok" {
		t.Fatal("success handling")
	}
	stage := ""
	if guard(func() {
		packageStep(func(...string) string { return "sensitive-fixture" }, func(s string) { stage = s }, "Installing packages", "true")
	}) == nil || stage != "Installing packages" {
		t.Fatal("untrusted guest output")
	}
}
func TestUplinkDiagnostics(t *testing.T) {
	const routes = `[{"dst":"default","dev":"eth0"},{"dst":"default","dev":"wifi0"}]`
	for adapters, want := range map[string]string{"eth0,wifi0": "all default adapters configured", "eth0": "some default routes use an unconfigured adapter", "usb0": "no default route uses a configured adapter"} {
		if got := uplinkStatus("DUMBSTACK_UPLINKS="+adapters+"\n", routes); got != want {
			t.Fatal(got)
		}
	}
}
