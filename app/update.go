package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const manifestURL = "https://raw.githubusercontent.com/sarvan-mantripragada/dumbstack/main/install/release.json"
const releaseBase = "https://github.com/sarvan-mantripragada/dumbstack/releases/download/"

var buildVersion = "dev"
var stableVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func versionNumber(version string) [3]int {
	ensure(stableVersion.MatchString(version), "Expected a stable Dumbstack release version")
	var parts [3]int
	for i, v := range strings.Split(version, ".") {
		parts[i], _ = strconv.Atoi(v)
	}
	return parts
}

func newer(candidate, current string) bool {
	base, rc, preview := strings.Cut(current, "-rc.")
	if preview {
		ensure(regexp.MustCompile("^[1-9][0-9]*$").MatchString(rc), "Invalid preview version")
	}
	a, b := versionNumber(candidate), versionNumber(base)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return preview
}

func fetchRelease(url string, limit int64) []byte {
	timeout := 30 * time.Second
	if url != manifestURL {
		timeout = 10 * time.Minute
		fmt.Println("  Downloading release…")
	}
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	client := http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.User != nil || (r.URL.Host != "github.com" && r.URL.Host != "release-assets.githubusercontent.com" && r.URL.Host != "objects.githubusercontent.com") {
			return fmt.Errorf("unexpected release redirect")
		}
		return nil
	}}
	res, err := client.Get(url)
	ensure(err == nil, "Cannot reach GitHub. Check internet access and retry.")
	defer res.Body.Close()
	ensure(res.StatusCode == http.StatusOK, "GitHub release unavailable: "+res.Status)
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	ensure(err == nil, "Download interrupted. Check your connection and retry.")
	ensure(len(data) > 0 && int64(len(data)) <= limit, "Incomplete or oversized release download")
	return data
}

type releaseInfo struct {
	Version string
	SHA256  map[string]string
}

func latestRelease(mode, current string, check bool, fetch func(string, int64) []byte) []byte {
	ensure(mode == "local" || mode == "lan" || mode == "tailscale", "Unknown edition")
	var release releaseInfo
	ensure(json.Unmarshal(fetch(manifestURL, 16384), &release) == nil, "Invalid release manifest")
	name := "dumbstack-" + mode
	sum := release.SHA256[name]
	_, err := hex.DecodeString(sum)
	ensure(err == nil && len(sum) == 64, "Missing or invalid edition checksum")
	if !newer(release.Version, current) {
		fmt.Printf("Dumbstack %s v%s is up to date.\n", mode, current)
		return nil
	}
	fmt.Printf("Dumbstack %s · v%s → v%s\n", mode, current, release.Version)
	if check {
		return nil
	}
	data := fetch(releaseBase+"v"+release.Version+"/"+name, 64<<20)
	ensure(fmt.Sprintf("%x", sha256.Sum256(data)) == sum, "Release checksum mismatch. Installation unchanged.")
	return data
}

func updateHost(manualSum string) {
	requireRoot()
	target, lockPath := binary, installDir
	if _, err := os.Stat(portableMarker); err == nil {
		portableBinary()
		ensure(readText(portableMarker) == "v1" && manualSum == "", "Use the installed Local update command")
		target, lockPath = commandPath, commandPath
	} else {
		installedOrigin("/")
	}
	lock, err := os.Open(lockPath)
	must(err)
	defer lock.Close()
	ensure(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "Stop the foreground app or wait for the active update first")
	var data []byte
	if manualSum == "" {
		running, e := os.Stat("/proc/self/exe")
		must(e)
		installed, e := os.Stat(target)
		must(e)
		ensure(os.SameFile(running, installed), "Run sudo dumbstack update using the installed command")
		data = latestRelease(edition, buildVersion, false, fetchRelease)
		if data == nil {
			return
		}
	} else {
		ensure(digestFile("/proc/self/exe") == manualSum, "Expected matching release checksum")
		data, err = os.ReadFile("/proc/self/exe")
		must(err)
	}
	if target == commandPath {
		next := commandPath + ".stage-" + nonce()
		defer os.Remove(next)
		newFile(next, data, 0755)
		must(os.Chmod(next, 0755))
		portableBinary()
		must(os.Rename(next, commandPath))
		fmt.Println("Updated. Run sudo dumbstack to start.")
		return
	}
	fmt.Println("  This restarts Dumbstack services. Wait for VM operations to finish.")
	updateNative(data)
}

// Leave headroom for filesystem metadata when staging the replacement executable.
func checkSpace(path string, required uint64) {
	var fs syscall.Statfs_t
	ensure(syscall.Statfs(path, &fs) == nil, "Cannot check installation filesystem")
	ensure(hasSpace(fs, required), "Insufficient free space to stage Dumbstack")
}
func hasSpace(fs syscall.Statfs_t, required uint64) bool {
	if fs.Bsize <= 0 {
		return false
	}
	block := uint64(fs.Bsize)
	return fs.Bavail > (required+(1<<20))/block
}
