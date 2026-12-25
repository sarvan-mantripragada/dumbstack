package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"

	"time"
)

func validLAN(p netip.Prefix) bool {
	return p.IsValid() && p.Addr().Is4() && p.Addr().IsPrivate() && p.Masked().Addr().IsPrivate() && p.Bits() >= 16 && p.Bits() <= 30 && !p.Overlaps(netip.MustParsePrefix("172.31.255.0/24"))
}
func lanAddress(p netip.Prefix) string { return p.Addr().String() + ":9443" }

var selectedLAN string

func chooseLAN() (netip.Prefix, string) {
	interfaces, e := net.Interfaces()
	must(e)
	var names []string
	var candidates []netip.Prefix
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || !nicName.MatchString(i.Name) {
			continue
		}
		if !physicalNIC(i.Name) {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !validLAN(p) || (selectedLAN != "" && selectedLAN != p.Addr().String()) {
				continue
			}

			names = append(names, i.Name)
			candidates = append(candidates, p)
		}
	}
	ensure(len(names) > 0, "No active LAN adapter with private IPv4 and /16 to /30 prefix. Check the server network.")
	if len(names) == 1 {
		return candidates[0], names[0]
	}
	ensure(selectedLAN == "", "LAN address belongs to multiple interfaces")
	idx := pickLAN(os.Stdin, os.Stdout, names, candidates)
	return candidates[idx], names[idx]
}

func pickLAN(in io.Reader, out io.Writer, names []string, addrs []netip.Prefix) int {
	fmt.Fprintln(out, "  Choose the dashboard network")
	for i, name := range names {
		fmt.Fprintf(out, "  %d   %s   %s\n", i+1, name, addrs[i])
	}
	fmt.Fprint(out, "  Network > ")
	var choice string
	_, err := fmt.Fscanln(in, &choice)
	if err == nil {
		for i := range names {
			if choice == fmt.Sprint(i+1) {
				return i
			}
		}
	}
	panic(refusal("No valid dashboard network selected"))
}

func lanGuard(p netip.Prefix, device string) string {
	return fmt.Sprintf(`
table inet dumbstack_guard {
 chain portal_lan {
  type filter hook input priority -11; policy accept;
  ip daddr %s tcp dport 9443 iifname != "%s" counter drop
  ip daddr %s tcp dport 9443 ip saddr != %s counter drop
 }
}
`, p.Addr(), device, p.Addr(), p.Masked())
}

func lanCertificate(ip netip.Addr) ([]byte, []byte, string) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(e)
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	must(e)
	now := time.Now()
	t := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Dumbstack LAN"}, IPAddresses: []net.IP{ip.AsSlice()}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	must(e)
	secret, e := x509.MarshalPKCS8PrivateKey(key)
	must(e)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret}), fmt.Sprintf("%X", sha256.Sum256(der))
}

type lanListener struct {
	net.Listener
	subnet netip.Prefix
}

func (l lanListener) Accept() (net.Conn, error) {
	for {
		c, e := l.Listener.Accept()
		if e != nil {
			return nil, e
		}
		if l.subnet.Contains(c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()) {
			return c, nil
		}
		c.Close()
	}
}
func serveLAN(s *http.Server, p netip.Prefix) error {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	s.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13}
	l, e := net.Listen("tcp4", lanAddress(p))
	if e != nil {
		return e
	}
	return s.ServeTLS(lanListener{l, p}, filepath.Join(dir, "lan.crt"), filepath.Join(dir, "lan.key"))
}
