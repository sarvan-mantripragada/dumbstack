package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/grandcat/zeroconf"
	"github.com/sethvargo/go-diceware/diceware"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const pairService = "_dumbstack._tcp"
const pairLifetime = 5 * time.Minute

type pairing struct {
	code     string
	expires  time.Time
	attempts int
	byIP     map[string]int
	used     bool
}

func newPairing() *pairing {
	words, e := diceware.Generate(3)
	must(e)
	return &pairing{code: strings.Join(words, "-"), expires: time.Now().Add(pairLifetime), byIP: map[string]int{}}
}

// The accept loop serializes claims. A correct attempt consumes the code even on rejection.
func (p *pairing) claim(ip, code string) bool {
	if p.used || time.Now().After(p.expires) || p.attempts >= 5 || p.byIP[ip] >= 3 {
		return false
	}
	p.attempts++
	p.byIP[ip]++
	a, b := sha256.Sum256([]byte(p.code)), sha256.Sum256([]byte(code))
	p.used = subtle.ConstantTimeCompare(a[:], b[:]) == 1
	return p.used
}
func meshDir(role string) string {
	base, e := os.UserConfigDir()
	must(e)
	d := filepath.Join(base, "dumbstack", role)
	must(os.MkdirAll(d, 0700))
	s, e := os.Lstat(d)
	must(e)
	ensure(s.IsDir() && s.Mode().Perm()&0077 == 0, "Require a private mesh directory")
	return d
}
func identity(d string) tls.Certificate {
	path := filepath.Join(d, "identity")
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		_, key, e := ed25519.GenerateKey(rand.Reader)
		must(e)
		b = key.Seed()
		newFile(path, b, 0600)
	} else {
		must(e)
	}
	key := ed25519.NewKeyFromSeed(b)
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, e := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	must(e)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
func fingerprint(der []byte) string {
	c, e := x509.ParseCertificate(der)
	if e != nil {
		return ""
	}
	k, ok := c.PublicKey.(ed25519.PublicKey)
	if !ok {
		return ""
	}
	sum := sha256.Sum256(k)
	return hex.EncodeToString(sum[:])
}
func peerPin(s tls.ConnectionState) string {
	if len(s.PeerCertificates) != 1 {
		return ""
	}
	return fingerprint(s.PeerCertificates[0].Raw)
}
func lan(name string) (net.Interface, netip.Prefix) {
	i, e := net.InterfaceByName(name)
	must(e)
	ensure(i.Flags&net.FlagUp != 0 && i.Flags&net.FlagMulticast != 0 && i.Flags&net.FlagLoopback == 0 && !strings.HasPrefix(name, "tailscale"), "Choose your physical LAN adapter")
	addrs, e := i.Addrs()
	must(e)
	for _, a := range addrs {
		p, e := netip.ParsePrefix(a.String())
		if e == nil && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 8 {
			return *i, p
		}
	}
	panic(refusal("Private LAN IPv4 required"))
}
func discover(i net.Interface, p netip.Prefix) netip.AddrPort {
	res, e := zeroconf.NewResolver(zeroconf.SelectIfaces([]net.Interface{i}), zeroconf.SelectIPTraffic(zeroconf.IPv4))
	must(e)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry)
	must(res.Browse(ctx, pairService, "local.", entries))
	for {
		select {
		case <-ctx.Done():
			panic(refusal("No pairing server on this LAN"))
		case entry, ok := <-entries:
			ensure(ok, "No pairing server found")
			for _, ip := range entry.AddrIPv4 {
				addr, ok := netip.AddrFromSlice(ip)
				if ok && p.Contains(addr.Unmap()) && entry.Port >= 1024 && entry.Port <= 65535 {
					return netip.AddrPortFrom(addr.Unmap(), uint16(entry.Port))
				}
			}
		}
	}
}

type invitation struct{ Control, Gateway, Pin, Name, Key string }
type hello struct{ Code, Device string }

var deviceRE = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$")

func localOnly(iface string) func(string, string, syscall.RawConn) error {
	return func(_, _ string, raw syscall.RawConn) error {
		var err error
		if e := raw.Control(func(fd uintptr) {
			err = unix.BindToDevice(int(fd), iface)
			if err == nil {
				err = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_TTL, 1)
			}
		}); e != nil {
			return e
		}
		return err
	}
}
func pairServer(d, adapter, control, gateway, user string, cert tls.Certificate) {
	i, p := lan(adapter)
	ensure(term.IsTerminal(0) && term.IsTerminal(1), "Offer requires a private terminal")
	lc := net.ListenConfig{Control: localOnly(adapter)}
	sock, e := lc.Listen(context.Background(), "tcp4", net.JoinHostPort(p.Addr().String(), "19444"))
	must(e)
	listener := sock.(*net.TCPListener)
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	name := "dumbstack-" + nonce()[:8]
	ad, e := zeroconf.RegisterProxy(name, pairService, "local.", port, name+".local.", []string{p.Addr().String()}, []string{"v=1"}, []net.Interface{i})
	must(e)
	stopOffer := sync.OnceFunc(func() { listener.Close(); ad.Shutdown() })
	defer stopOffer()
	ticket := newPairing()
	pin := fingerprint(cert.Certificate[0])
	fmt.Printf("Server fingerprint  %s\nPairing words       %s\nExpires in five minutes.\n", pin[:24], ticket.code)
	must(listener.SetDeadline(ticket.expires))
	seen := map[string]int{}
	for count := 0; count < 30 && ticket.attempts < 5 && !ticket.used; count++ {
		raw, e := listener.AcceptTCP()
		if e != nil {
			break
		}
		ip := raw.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
		if !p.Contains(ip) || seen[ip.String()] >= 6 {
			raw.Close()
			continue
		}
		seen[ip.String()]++
		func() {
			defer raw.Close()
			conn := tls.Server(raw, &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAnyClientCert})
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			if conn.Handshake() != nil {
				return
			}
			fp := peerPin(conn.ConnectionState())
			if fp == "" {
				return
			}
			conn.SetDeadline(time.Now().Add(min(90*time.Second, time.Until(ticket.expires))))
			var msg hello
			if json.NewDecoder(io.LimitReader(conn, 1024)).Decode(&msg) != nil || !deviceRE.MatchString(msg.Device) || !ticket.claim(ip.String(), msg.Code) {
				return
			}
			stopOffer()
			fmt.Printf("Request from %s (%s) · key %s\n", msg.Device, ip, fp[:24])
			fmt.Print("Type APPROVE to grant dashboard login access, or DENY › ")
			replies := make(chan string, 1)
			go func() { var ans string; fmt.Scanln(&ans); replies <- ans }()
			var answer string
			select {
			case answer = <-replies:
			case <-time.After(time.Until(ticket.expires)):
				return
			}
			if answer != "APPROVE" || time.Now().After(ticket.expires) {
				return
			}
			conn.SetDeadline(ticket.expires)
			id := "ds-" + nonce()[:20]
			key, keyID := headKey(user)
			if time.Now().After(ticket.expires) {
				return
			}
			path := filepath.Join(d, id)
			newFile(path, []byte(fp+" "+keyID), 0600)
			if json.NewEncoder(conn).Encode(invitation{control, gateway, pin, id, key}) != nil {
				os.Remove(path)
				return
			}
			fmt.Println("Approved", id)
		}()
	}
	if !ticket.used {
		fmt.Println("Pairing expired or attempt limit reached.")
	}
}
func pairClient(d, adapter string, cert tls.Certificate) invitation {
	absent(filepath.Join(d, "peer.json"))
	i, p := lan(adapter)
	fmt.Println("Looking for Dumbstack on", adapter)
	dst := discover(i, p)
	dial := net.Dialer{Control: localOnly(adapter), Timeout: 6 * time.Second, LocalAddr: &net.TCPAddr{IP: p.Addr().AsSlice()}}
	raw, e := dial.Dial("tcp4", dst.String())
	must(e)
	defer raw.Close()
	// Discovery is untrusted. Require out-of-band pin confirmation before sending words.
	conn := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, Certificates: []tls.Certificate{cert}, VerifyConnection: func(s tls.ConnectionState) error {
		if peerPin(s) == "" {
			return fmt.Errorf("missing identity")
		}
		return nil
	}})
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	must(conn.Handshake())
	pin := peerPin(conn.ConnectionState())
	fmt.Printf("Found %s · fingerprint %s\nCompare all 24 characters on the server before entering the words.\n", dst, pin[:24])
	confirm("MATCH")
	code := strings.ToLower(strings.TrimSpace(hidden("Three words separated by hyphens")))
	host, _ := os.Hostname()
	if !deviceRE.MatchString(host) {
		host = "laptop"
	}
	fmt.Println("Your device key", fingerprint(cert.Certificate[0])[:24], "· awaiting administrator approval")
	conn.SetDeadline(time.Now().Add(pairLifetime))
	must(json.NewEncoder(conn).Encode(hello{code, host}))
	var v invitation
	ensure(json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&v) == nil && v.Pin == pin && validInvite(v) && v.Key != "", "Pairing denied, expired or interrupted")
	return v
}
func headKey(user string) (string, string) {
	id, e := strconv.ParseUint(user, 10, 64)
	ensure(e == nil && id > 0, "Expected numeric Headscale user ID")
	out, e := commandOutput(10, "", "headscale", "preauthkeys", "create", "--user", user, "--expiration", "2m", "--output", "json")
	var obj struct {
		Key string
		ID  json.Number
	}
	ensure(e == nil && json.Unmarshal([]byte(out), &obj) == nil && obj.Key != "", "Cannot create a one-use Headscale key. Check local Headscale CLI access.")
	ensure(obj.ID.String() != "", "Missing Headscale key ID")
	return obj.Key, obj.ID.String()
}
