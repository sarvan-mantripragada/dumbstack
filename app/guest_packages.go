package main

import (
	"slices"
	"strings"
)

type guestCommand func(...string) string

// Never persist a guest-provided message or use it as a command argument.
func packageStep(guest guestCommand, stage func(string), label string, args ...string) {
	stage(label)
	result := guest(append([]string{"sh", "-ec", script("packages"), "sh"}, args...)...)
	if result == "ok" {
		return
	}
	reason := map[string]string{
		"space":       "guest disk full",
		"dns":         "guest DNS lookup failed",
		"lock":        "package manager busy",
		"trust":       "repository verification failed",
		"network":     "package mirror unreachable",
		"unavailable": "package unavailable",
	}[result]
	if reason != "" {
		stage(label + " — " + reason)
	}
	panic(refusal("Guest package operation failed"))
}

const missingAlpine = `for pkg do
 apk info -e "$pkg" >/dev/null 2>&1 || echo "$pkg"
done`

func missingGuestPackages(guest guestCommand, probe string, required []string) []string {
	missing := strings.Fields(guest(append([]string{"sh", "-ec", probe, "sh"}, required...)...))
	ensure(len(missing) <= len(required), "Invalid guest package count")
	for _, pkg := range missing {
		ensure(slices.Contains(required, pkg), "Unexpected guest package")
	}
	return missing
}
