package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"tailscale.com/tsnet"
	"time"
)

const meshUsage = `dumbstack mesh server https://headscale.example USER_ID
dumbstack mesh offer LAN_INTERFACE
dumbstack mesh pair LAN_INTERFACE
dumbstack mesh connect [VM_TAILSCALE_IP]
dumbstack mesh devices
dumbstack mesh revoke DEVICE_ID`
const localUI = "localhost:18443"

var meshName = regexp.MustCompile("^ds-[a-f0-9]{20}$")
var pinRE = regexp.MustCompile("^[a-f0-9]{64}$")

func controlOK(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.User == nil && u.Hostname() != "" && s == "https://"+u.Host
}
func privateMeshIP(ip string) bool {
	x, e := netip.ParseAddr(ip)
	return e == nil && netip.MustParsePrefix("100.64.0.0/10").Contains(x)
}
func validInvite(v invitation) bool {
	return meshName.MatchString(v.Name) && controlOK(v.Control) && privateMeshIP(v.Gateway) && pinRE.MatchString(v.Pin)
}
func meshUp(d, name, control, key string) *tsnet.Server {
	ensure(controlOK(control), "Headscale needs an HTTPS origin")
	for _, v := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_ID", "TS_CLIENT_SECRET", "TS_ID_TOKEN", "TS_OAUTH_SECRET"} {
		ensure(os.Getenv(v) == "", "Remove inherited Tailscale credentials from the pairing process")
	}
	must(os.Setenv("TS_NO_LOGS_NO_SUPPORT", "true"))
	silent := func(string, ...any) {}
	s := &tsnet.Server{Dir: filepath.Join(d, "state"), Hostname: name, ControlURL: control, AuthKey: key, Logf: silent, UserLogf: silent}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	_, e := s.Up(ctx)
	if e != nil {
		s.Close()
		panic(refusal("Headscale enrollment unavailable. Check HTTPS, node policy and reachability."))
	}
	ip, _ := s.TailscaleIPs()
	ensure(privateMeshIP(ip.String()), "Expected a Headscale IPv4 address")
	fmt.Println("Private device address", ip)
	return s
}
func peerAllowed(d, pin string) bool {
	if !pinRE.MatchString(pin) {
		return false
	}
	entries, e := os.ReadDir(d)
	if e != nil {
		return false
	}
	for _, f := range entries {
		if meshName.MatchString(f.Name()) && f.Type().IsRegular() {
			b, e := os.ReadFile(filepath.Join(d, f.Name()))
			if e == nil && strings.HasPrefix(string(b), pin+" ") {
				return true
			}
		}
	}
	return false
}
func meshTLS(d string, cert tls.Certificate) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAnyClientCert, SessionTicketsDisabled: true, VerifyConnection: func(c tls.ConnectionState) error {
		if !peerAllowed(d, peerPin(c)) {
			return errors.New("unpaired")
		}
		return nil
	}}
}
func clientTLS(pin string, cert tls.Certificate) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, InsecureSkipVerify: true, VerifyConnection: func(c tls.ConnectionState) error {
		if !pinRE.MatchString(pin) || peerPin(c) != pin {
			return errors.New("gateway key changed")
		}
		return nil
	}}
}
func stream(a, b net.Conn) {
	defer a.Close()
	defer b.Close()
	done := make(chan struct{}, 2)
	pipe := func(to, from net.Conn) { io.Copy(to, from); done <- struct{}{} }
	go pipe(a, b)
	go pipe(b, a)
	<-done
}
func meshListen(s *tsnet.Server, port string) net.Listener {
	ip, _ := s.TailscaleIPs()
	l, e := s.Listen("tcp", net.JoinHostPort(ip.String(), port))
	must(e)
	return l
}
func meshAccept(l net.Listener, d string, cfg *tls.Config, fn func(net.Conn)) {
	slots := make(chan struct{}, 32)
	for {
		raw, e := l.Accept()
		if e != nil {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			raw.Close()
			continue
		}
		go func() {
			defer func() { <-slots }()
			defer raw.Close()
			c := tls.Server(raw, cfg)
			c.SetDeadline(time.Now().Add(10 * time.Second))
			if c.Handshake() != nil {
				return
			}
			pin := peerPin(c.ConnectionState())
			c.SetDeadline(time.Time{})
			done := make(chan struct{})
			defer close(done)
			go func() {
				ticker := time.NewTicker(time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-done:
						return
					case <-ticker.C:
						if !peerAllowed(d, pin) {
							raw.Close()
							return
						}
					}
				}
			}()
			fn(c)
		}()
	}
}

// Each accepted, authenticated connection is proxied independently so revocation
// also closes upgraded WebSocket and SSH sessions.
type singleListener struct {
	conn net.Conn
	done chan struct{}
}

func (l *singleListener) Accept() (net.Conn, error) {
	if l.conn != nil {
		c := l.conn
		l.conn = nil
		return c, nil
	}
	<-l.done
	return nil, net.ErrClosed
}
func (l *singleListener) Close() error   { return nil }
func (l *singleListener) Addr() net.Addr { return &net.TCPAddr{} }

type watchedConn struct {
	net.Conn
	done chan struct{}
}

func (c watchedConn) Close() error {
	select {
	case c.done <- struct{}{}:
	default:
	}
	return c.Conn.Close()
}
func portalProxy(origin, admin string) http.Handler {
	proxy := &httputil.ReverseProxy{ErrorLog: log.New(io.Discard, "", 0), Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Scheme = "http"
		r.Out.URL.Host = "127.0.0.1:8787"
		r.Out.Host = strings.TrimPrefix(origin, "https://")
		r.Out.Header.Set("Tailscale-User-Login", admin)
		if r.In.Header.Get("Origin") != "" {
			r.Out.Header.Set("Origin", origin)
		}
	}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")
		if r.Host != localUI || r.URL.IsAbs() || len(origins) > 1 || len(origins) == 1 && origins[0] != "http://"+localUI || len(origins) == 0 && (r.Method != "GET" || r.Header.Get("Upgrade") != "" || r.URL.Path == "/api/watch" || strings.HasPrefix(r.URL.Path, "/console/")) {
			http.Error(w, "Denied", 403)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}
func serveMesh(d, user, control string, cert tls.Certificate) {
	origin, admin := os.Getenv("ORIGIN"), os.Getenv("ADMIN_LOGIN")
	ensure(controlOK(origin) && admin != "", "Set the portal ORIGIN and ADMIN_LOGIN in the gateway environment")
	ensure(controlOK(control), "Expected an HTTPS Headscale origin")
	config := filepath.Join(d, "server.json")
	key := ""
	if _, e := os.Stat(config); os.IsNotExist(e) {
		key, _ = headKey(user)
	} else {
		var prev invitation
		must(json.Unmarshal([]byte(readText(config)), &prev))
		ensure(prev.Control == control && prev.Name == user, "Different existing Headscale configuration")
	}
	s := meshUp(d, "dumbstack-gateway", control, key)
	defer s.Close()
	ip, _ := s.TailscaleIPs()
	cfg := meshTLS(d, cert)
	l := meshListen(s, "18443")
	defer l.Close()
	allow := map[string]bool{}
	for _, ip := range strings.Fields(strings.ReplaceAll(os.Getenv("DUMBSTACK_VM_IPS"), ",", " ")) {
		ensure(privateMeshIP(ip), "Invalid VM IP")
		allow[ip] = true
	}
	if len(allow) > 0 {
		ssh := meshListen(s, "18222")
		defer ssh.Close()
		go meshAccept(ssh, d, cfg, func(c net.Conn) {
			c.SetDeadline(time.Now().Add(5 * time.Second))
			var addr [4]byte
			if _, e := io.ReadFull(c, addr[:]); e != nil {
				return
			}
			dst := netip.AddrFrom4(addr).String()
			if !allow[dst] {
				return
			}
			remote, e := net.DialTimeout("tcp", dst+":22", 5*time.Second)
			if e == nil {
				c.SetDeadline(time.Time{})
				stream(c, remote)
			}
		})
	}
	tmp := config + "." + nonce()
	newFile(tmp, []byte(encode(invitation{Control: control, Name: user, Gateway: ip.String(), Pin: fingerprint(cert.Certificate[0])})), 0600)
	must(os.Rename(tmp, config))
	fmt.Println("Gateway ready. In another terminal run dumbstack mesh offer LAN_INTERFACE")
	h := portalProxy(origin, admin)
	meshAccept(l, d, cfg, func(c net.Conn) {
		done := make(chan struct{}, 1)
		srv := http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
		srv.Serve(&singleListener{conn: watchedConn{c, done}, done: done})
	})
}
func connectMesh(s *tsnet.Server, v invitation, cert tls.Certificate, target string) {
	dial := func(port string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		raw, e := s.Dial(ctx, "tcp", v.Gateway+":"+port)
		if e != nil {
			return nil, e
		}
		c := tls.Client(raw, clientTLS(v.Pin, cert))
		if e = c.HandshakeContext(ctx); e != nil {
			raw.Close()
			return nil, e
		}
		return c, nil
	}
	if target != "" {
		ensure(privateMeshIP(target), "Expected authorized VM IP")
		l, e := net.Listen("tcp4", "127.0.0.1:18222")
		must(e)
		defer l.Close()
		fmt.Println("SSH to 127.0.0.1 port 18222 for", target)
		go func() {
			for {
				c, e := l.Accept()
				if e != nil {
					return
				}
				go func() {
					defer c.Close()
					r, e := dial("18222")
					if e != nil {
						return
					}
					defer r.Close()
					if _, e = r.Write(netip.MustParseAddr(target).AsSlice()); e == nil {
						stream(c, r)
					}
				}()
			}
		}()
	}
	l, e := net.Listen("tcp4", "127.0.0.1:18443")
	must(e)
	defer l.Close()
	fmt.Println("Dashboard  http://" + localUI + "  ·  keep this window open")
	for {
		c, e := l.Accept()
		must(e)
		go func() {
			defer c.Close()
			r, e := dial("18443")
			if e == nil {
				stream(c, r)
			}
		}()
	}
}
func revokeDevice(d, id string) {
	ensure(meshName.MatchString(id), "Invalid device ID")
	path := filepath.Join(d, id)
	if _, e := os.Stat(path); e == nil {
		must(os.Rename(path, path+".revoked"))
	}
	pin, keyID, ok := strings.Cut(readText(path+".revoked"), " ")
	ensure(ok && pinRE.MatchString(pin) && keyID != "", "Unknown pairing")
	fmt.Println("Gateway access revoked")
	raw, e := commandOutput(15, "", "headscale", "nodes", "list", "-o", "json")
	must(e)
	var nodes []row
	must(json.Unmarshal([]byte(raw), &nodes))
	matches := []string{}
	for _, n := range nodes {
		if (n["givenName"] == id || n["given_name"] == id) && fmt.Sprint(n.object("pre_auth_key")["id"]) == keyID {
			if n.integer("id") > 0 {
				matches = append(matches, strconv.Itoa(n.integer("id")))
			}
		}
	}
	ensure(len(matches) == 1, "Check Headscale manually. No unique matching registered node.")
	_, e = commandOutput(15, "", "headscale", "nodes", "delete", "--identifier", matches[0], "--force")
	ensure(e == nil, "Headscale deletion failed. Retry revocation.")
	fmt.Println("Headscale node removed")
}
func meshCommand(args []string) {
	if len(args) == 0 || args[0] == "--help" {
		fmt.Println(meshUsage)
		return
	}
	ensure(os.Geteuid() != 0, "Use a dedicated unprivileged account")
	mode := args[0]
	role := "gateway"
	if mode == "pair" || mode == "connect" {
		role = "client"
	}
	d := meshDir(role)
	cert := identity(d)
	switch mode {
	case "server":
		ensure(len(args) == 3, meshUsage)
		serveMesh(d, args[2], args[1], cert)
	case "devices":
		entries, e := os.ReadDir(d)
		must(e)
		for _, f := range entries {
			if meshName.MatchString(f.Name()) {
				fmt.Println(f.Name())
			}
		}
	case "revoke":
		ensure(len(args) == 2 && meshName.MatchString(args[1]), meshUsage)
		confirm("REVOKE")
		revokeDevice(d, args[1])
	case "offer":
		ensure(len(args) == 2, meshUsage)
		var cfg invitation
		must(json.Unmarshal([]byte(readText(filepath.Join(d, "server.json"))), &cfg))
		ensure(cfg.Pin == fingerprint(cert.Certificate[0]), "Gateway identity changed")
		pairServer(d, args[1], cfg.Control, cfg.Gateway, cfg.Name, cert)
	case "pair", "connect":
		path := filepath.Join(d, "peer.json")
		var v invitation
		target := ""
		if mode == "pair" {
			ensure(len(args) == 2, meshUsage)
			v = pairClient(d, args[1], cert)
		} else {
			ensure(len(args) <= 2, meshUsage)
			if len(args) == 2 {
				target = args[1]
			}
			must(json.Unmarshal([]byte(readText(path)), &v))
			ensure(v.Key == "" && validInvite(v), "Invalid saved connection")
		}
		s := meshUp(d, v.Name, v.Control, v.Key)
		defer s.Close()
		if mode == "pair" {
			v.Key = ""
			newFile(path, []byte(encode(v)), 0600)
		}
		connectMesh(s, v, cert, target)
	default:
		panic(refusal(meshUsage))
	}
}
