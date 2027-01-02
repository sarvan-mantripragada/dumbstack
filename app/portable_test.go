package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableLifetime(t *testing.T) {
	for _, fail := range []bool{false, true} {
		dir := t.TempDir()
		var calls []string
		run := func(cmd string, args ...string) string {
			calls = append(calls, cmd+" "+strings.Join(args, " "))
			if fail && args[0] == "start" {
				panic(refusal("fixture failure"))
			}
			return "not-found"
		}
		failure := guard(func() {
			portableSession(dir, run, func() {
				for name := range portableUnits() {
					text := readText(filepath.Join(dir, name))
					if strings.Contains(text, installDir) || strings.Contains(text, "[Install]") || strings.HasSuffix(name, ".service") && !strings.Contains(text, "ExecStart="+commandPath+" ") {
						t.Fatal(text)
					}
				}
			})
		})
		entries, err := os.ReadDir(dir)
		log := strings.Join(calls, "\n")
		if err != nil || len(entries) != 0 || (failure != nil) != fail || !strings.Contains(log, "systemctl stop ") || strings.Contains(log, "enable") || strings.Contains(log, "guard.service") {
			t.Fatal(failure, entries, log)
		}
	}
}

func TestPortableRemoval(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "dumbstack")
	newFile(p, nil, 0755)
	f, e := os.Open(p)
	must(e)
	defer f.Close()
	info, e := f.Stat()
	must(e)
	if !sameExecutable(p, info) {
		t.Fatal("missing original")
	}
	must(os.Remove(p))
	if sameExecutable(p, info) {
		t.Fatal("still running after unlink")
	}
	newFile(p, nil, 0755)
	if sameExecutable(p, info) {
		t.Fatal("replacement accepted")
	}
}

func TestKeepVMData(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"etc/dumbstack/host", "etc/dumbstack/admin", "etc/dumbstack/secret", "var/lib/dumbstack/cloud.db", "var/lib/dumbstack-helper/cloud.db", "var/lib/dumbstack-helper/backups/test/export"} {
		p := filepath.Join(root, file)
		must(os.MkdirAll(filepath.Dir(p), 0700))
		newFile(p, []byte("saved"), 0600)
	}
	clearConfig(root)
	for _, file := range []string{"etc/dumbstack/host", "etc/dumbstack/admin", "etc/dumbstack/secret", "var/lib/dumbstack/cloud.db"} {
		absent(filepath.Join(root, file))
	}
	for _, file := range []string{"var/lib/dumbstack-helper/cloud.db", "var/lib/dumbstack-helper/backups/test/export"} {
		if readText(filepath.Join(root, file)) != "saved" {
			t.Fatal(file)
		}
	}
	if guard(func() { checkRemovalPaths("1 2 3 / /var/lib/dumbstack-helper/backups rw", "/var/lib/dumbstack-helper") }) == nil {
		t.Fatal("accepted mounted backup")
	}
}

func TestPurgeOwnership(t *testing.T) {
	a := testAgent(t)
	id := nonce()
	a.exec("INSERT INTO vm(name,uid,stage) VALUES(?,?,?)", "vm-one", id, "Ready")
	a.exec("INSERT INTO volumes VALUES(?,?,?)", id, "data-123456abcdef", 1)
	vm := row{"name": "vm-one", "type": "virtual-machine", "config": map[string]any{"user.dumbstack": id}}
	vol := row{"name": "data-123456abcdef", "type": "custom"}
	if plan := purgePlan(a, []row{vm}, []row{vol}); len(plan) != 2 || plan[0] != "delete local:vm-one --force" {
		t.Fatal(plan)
	}
	for _, other := range []row{{"name": "other"}, {"name": "vm-one", "type": "virtual-machine", "config": map[string]any{"user.dumbstack": nonce()}}} {
		if guard(func() { purgePlan(a, []row{vm, other}, nil) }) == nil {
			t.Fatal("accepted unknown VM")
		}
	}
	if guard(func() { purgePlan(a, nil, []row{{"name": "other", "type": "custom"}}) }) == nil {
		t.Fatal("accepted foreign volume")
	}
	a.exec("UPDATE vm SET stage='Booting'")
	if guard(func() { purgePlan(a, nil, nil) }) == nil {
		t.Fatal("accepted busy host")
	}
}
