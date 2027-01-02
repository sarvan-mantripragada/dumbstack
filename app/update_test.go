package main

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestLatestRelease(t *testing.T) {
	for _, mode := range []string{"local", "lan", "tailscale"} {
		data := []byte(mode)
		calls := 0
		fetch := func(url string, limit int64) []byte {
			calls++
			if url == manifestURL {
				return []byte(fmt.Sprintf(`{"version":"0.10.0","sha256":{"dumbstack-%s":"%x"}}`, mode, sha256.Sum256(data)))
			}
			if url != releaseBase+"v0.10.0/dumbstack-"+mode {
				t.Fatal(url)
			}
			return data
		}
		for _, v := range []string{"0.10.0", "1.0.0"} {
			if latestRelease(mode, v, false, fetch) != nil {
				t.Fatal("downgrade")
			}
		}
		latestRelease(mode, "0.9.0", true, fetch)
		if calls != 3 {
			t.Fatal("unexpected download")
		}
		if string(latestRelease(mode, "0.9.0", false, fetch)) != mode || calls != 5 {
			t.Fatal(mode)
		}
	}
}
func TestInvalidUpdate(t *testing.T) {
	for _, v := range []string{"1.2.3", "1.0.0-rc1", "../bad", "01.2.3"} {
		if guard(func() {
			latestRelease("local", "0.5.2", false, func(url string, _ int64) []byte {
				if url == manifestURL {
					return []byte(fmt.Sprintf(`{"version":"%s","sha256":{"dumbstack-local":"%s"}}`, v, strings.Repeat("0", 64)))
				}
				if v != "1.2.3" {
					t.Fatal("untrusted tag")
				}
				return []byte("changed")
			})
		}) == nil {
			t.Fatal(v)
		}
	}
}

func TestPreviewUpdate(t *testing.T) {
	if newer("0.6.4", "0.6.6-rc.1") || !newer("0.6.6", "0.6.6-rc.1") || newer("0.6.6", "0.6.6") {
		t.Fatal("preview update order")
	}
}
