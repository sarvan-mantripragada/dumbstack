package main

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type serviceRunner func(string, ...string) string

var appUnits = []string{"dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service"}

func installedOrigin(root string) string {
	marker, err := os.ReadFile(filepath.Join(root, installDir, "native"))
	ensure(err == nil && string(marker) == "v1", "A native Dumbstack installation is required")
	data, err := os.ReadFile(filepath.Join(root, "etc/dumbstack/host"))
	ensure(err == nil, "Cannot read the installed host configuration")
	config := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		key, value, ok := strings.Cut(line, "=")
		ensure(ok, "Invalid host configuration")
		config[key] = value
	}
	origin := config["ORIGIN"]
	valid := false
	switch edition {
	case "local":
		valid = string(data) == hostEnvironment("local", "", "")
	case "lan":
		prefix, e := netip.ParsePrefix(config["DUMBSTACK_LAN"])
		valid = e == nil && validLAN(prefix) && config["DUMBSTACK_MODE"] == "lan" && origin == "https://"+lanAddress(prefix)
	case "tailscale":
		valid = config["DUMBSTACK_MODE"] == "" && config["ADMIN_LOGIN"] != "" && strings.HasPrefix(origin, "https://") && strings.HasSuffix(origin, ".ts.net")
	}
	ensure(valid, "Use the installer matching the installed edition")
	return origin
}

const serveTarget = "http://127.0.0.1:8787"

// A shared or edited Serve configuration requires manual review.
func serveActive(origin string, run serviceRunner) bool {
	var current map[string]any
	must(json.Unmarshal([]byte(run("tailscale", "serve", "status", "--json")), &current))
	if len(current) == 0 {
		return false
	}
	host := strings.TrimPrefix(origin, "https://") + ":443"
	expected := map[string]any{
		"TCP": map[string]any{"443": map[string]any{"HTTPS": true}},
		"Web": map[string]any{host: map[string]any{"Handlers": map[string]any{"/": map[string]any{"Proxy": serveTarget}}}},
	}
	ensure(reflect.DeepEqual(current, expected), "Tailscale Serve configuration differs from the installed dashboard. Review tailscale serve status before proceeding.")
	return true
}

func manage(root, action string, run serviceRunner) {
	origin := installedOrigin(root)
	if action == "status" {
		fmt.Printf("Dumbstack · %s\nDashboard  %s\n", edition, origin)
		for _, name := range []string{"dumbstack.service", "dumbstack-helper.socket", "dumbstack-helper.service", "dumbstack-quota.service", "dumbstack-guard.service"} {
			fmt.Printf("  %-24s %s\n", name, run("systemctl", "show", "--property=ActiveState", "--value", name))
		}
		if edition == "tailscale" {
			fmt.Println("  Serve configured        ", serveActive(origin, run))
		}
		return
	}
	active := edition == "tailscale" && serveActive(origin, run)
	switch action {
	case "stop", "uninstall":
		if active {
			run("tailscale", "serve", "--bg", "--https=443", "off")
		}
		if action == "uninstall" {
			uninstallApp(root, run)
			return
		}
		run("systemctl", append([]string{"stop"}, appUnits...)...)
		fmt.Println("Dumbstack stopped. Running VMs keep their network isolation and CPU limits.")
	case "start", "restart":
		run("systemctl", "start", "dumbstack-guard.service", "dumbstack-quota.service")
		run("systemctl", append([]string{action}, appUnits...)...)
		if edition == "tailscale" && !active {
			run("tailscale", "serve", "--bg", serveTarget)
		}
		fmt.Println("Dashboard  " + origin)
	}
}
