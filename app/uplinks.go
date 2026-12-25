package main

import (
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
)

var nicName = regexp.MustCompile("^[a-zA-Z0-9_.-]{1,15}$")

func physicalNIC(name string) bool {
	_, err := os.Stat("/sys/class/net/" + name + "/device")
	return err == nil
}

// Linux selects the route. Permit only the explicitly discovered egress devices.
func hostUplinks(routes []row, physical func(string) bool) []string {
	var names []string
	for _, r := range routes {
		if r["dst"] != "default" {
			if p, e := netip.ParsePrefix(r.str("dst")); e == nil {
				ensure(!p.Overlaps(netip.MustParsePrefix("172.31.255.0/24")), "Network conflict")
			}
			continue
		}
		name := r.str("dev")
		ensure(nicName.MatchString(name) && name != "." && name != ".." && name != "lo" && name != "tailscale0" && name != "dumbstack0" && r["nexthops"] == nil, "Review default network route")
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	ensure(len(names) > 0, "No IPv4 default route")
	if len(names) > 1 {
		for _, name := range names {
			ensure(physical(name), "Multiple default routes include a virtual adapter. Review routing before setup.")
		}
	}
	slices.Sort(names)
	return names
}

func guestGuard(names []string) string {
	var devices []string
	for _, name := range names {
		devices = append(devices, fmt.Sprintf("%q", name))
	}
	match := strings.Join(devices, ", ")
	if len(devices) > 1 {
		match = "{ " + match + " }"
	}
	return strings.ReplaceAll(bundled("dumbstack.nft"), `"{{UPLINK}}"`, match)
}
