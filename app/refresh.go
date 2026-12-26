package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

func expandedGuard(saved, rules string, routes []row, physical func(string) bool) (string, string) {
	names := hostUplinks(routes, physical)
	old := strings.TrimSuffix(strings.TrimPrefix(saved, "DUMBSTACK_UPLINKS="), "\n")
	previous := strings.Split(old, ",")
	ensure(saved == "DUMBSTACK_UPLINKS="+old+"\n" && rules == guestGuard(previous), "Custom guard or adapter configuration. Review manually.")
	for _, name := range previous {
		ensure(slices.Contains(names, name), "Connect all previously configured adapters first")
	}
	for _, name := range names {
		ensure(physical(name), "Expected physical adapters")
	}
	return "DUMBSTACK_UPLINKS=" + strings.Join(names, ",") + "\n", guestGuard(names)
}

func saveNetwork(path, data string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".uplink-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func refreshUplinks() {
	ensure(edition == "local" && installedOrigin("/") == localOrigin, "Only available on Local installations")
	lock, err := os.Open(installDir)
	must(err)
	defer lock.Close()
	ensure(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "Another update is running")
	const config = "/etc/dumbstack/uplink"
	const guardPath = "/etc/dumbstack-guard.nft"
	saved, err := os.ReadFile(config)
	must(err)
	rules, err := os.ReadFile(guardPath)
	must(err)
	var routes []row
	must(json.Unmarshal([]byte(system("ip", "-j", "-4", "route", "show", "default")), &routes))
	next, nft := expandedGuard(string(saved), string(rules), routes, physicalNIC)
	if next == string(saved) {
		fmt.Println("Already configured")
		return
	}
	// Replace only our inet table in one transaction. Leave bridge isolation live.
	inet, _, ok := strings.Cut(nft, "create table bridge dumbstack_ports")
	ensure(ok, "Unexpected guard template")
	batch := "delete table inet dumbstack_guard\n" + inet
	_, err = commandOutput(10, batch, "nft", "--check", "-f", "-")
	ensure(err == nil, "Cannot validate guard")
	fmt.Printf("VM egress adapters: %s → %s\nReplace the Dumbstack inet guard and save these adapters.\n", strings.TrimSpace(strings.TrimPrefix(string(saved), "DUMBSTACK_UPLINKS=")), strings.TrimSpace(strings.TrimPrefix(next, "DUMBSTACK_UPLINKS=")))
	confirm("APPLY")
	must(saveNetwork(guardPath, nft))
	err = saveNetwork(config, next)
	if err == nil {
		_, err = commandOutput(10, batch, "nft", "-f", "-")
	}
	if err != nil {
		a := saveNetwork(guardPath, string(rules))
		b := saveNetwork(config, string(saved))
		ensure(a == nil && b == nil, "Rollback incomplete. Inspect guard and uplink files.")
		ensure(false, "Could not apply guard. Check live rules before retrying.")
	}
	fmt.Println("VM adapters saved. Network counters refresh on the next helper restart.")
}
