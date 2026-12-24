package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func nextEvent(t *testing.T, s *link) wireEvent {
	t.Helper()
	select {
	case e, ok := <-s.events:
		if !ok {
			t.Fatal("event stream closed")
		}
		return e
	case <-time.After(4 * time.Second):
		t.Fatal("event timeout")
		return wireEvent{}
	}
}
func tcpWorld(t *testing.T) (net.Listener, world) {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	return l, world{Name: "Fixture", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port}
}
func TestRealSocketWorldFragmentedPromptSendAndAsyncText(t *testing.T) {
	l, w := tcpWorld(t)
	server := make(chan error, 1)
	go func() {
		server <- func() error {
			c, e := l.Accept()
			if e != nil {
				return e
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(4 * time.Second))
			for _, p := range []string{"\xff", "\xfb", "\x01", "\x1b[3", "1mRead", "y: \x1b[0m"} {
				if _, e = io.WriteString(c, p); e != nil {
					return e
				}
			}
			b := bufio.NewReader(c)
			r := make([]byte, 3)
			if _, e = io.ReadFull(b, r); e != nil {
				return e
			}
			if string(r) != "\xff\xfd\x01" {
				return &net.AddrError{Err: "bad negotiation", Addr: strconv.Quote(string(r))}
			}
			s, e := b.ReadString('\n')
			if e != nil {
				return e
			}
			if s != "say one;two \r\n" {
				return &net.AddrError{Err: "bad command", Addr: strconv.Quote(s)}
			}
			_, e = io.WriteString(c, "\r\nAsync world reply\n")
			return e
		}()
	}()
	s := openLink(w, nil)
	defer s.cancel()
	if e := nextEvent(t, s); e.kind != "connected" {
		t.Fatalf("unexpected %v", e.kind)
	}
	var text strings.Builder
	for !strings.Contains(text.String(), "Ready: ") {
		e := nextEvent(t, s)
		if e.kind != "text" {
			t.Fatalf("unexpected %v", e.kind)
		}
		text.WriteString(e.text)
	}
	command, _ := frameCommand("say one;two ")
	if !s.send(command) {
		t.Fatal("queue unavailable")
	}
	wrote, closed := false, false
	for !closed {
		e := nextEvent(t, s)
		switch e.kind {
		case "text":
			text.WriteString(e.text)
		case "sent":
			wrote = true
		case "closed":
			closed = true
		default:
			t.Fatal(e.kind)
		}
	}
	if !wrote || !strings.Contains(text.String(), "Async world reply\n") {
		t.Fatalf("sent=%v transcript=%q", wrote, text.String())
	}
	if e := <-server; e != nil {
		t.Fatal(e)
	}
}

func localCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "loopback fixture"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := x509.ParseCertificate(der)
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}
func TestVerifiedDirectTLSWorld(t *testing.T) {
	l, w := tcpWorld(t)
	w.TLS = true
	cert, roots := localCert(t)
	server := make(chan string, 1)
	go func() {
		c, e := tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{cert}}).Accept()
		if e != nil {
			server <- "accept failed"
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		io.WriteString(c, "TLS ready: ")
		got, _ := bufio.NewReader(c).ReadString('\n')
		server <- got
		io.WriteString(c, "Confirmed\n")
	}()
	s := openLink(w, roots)
	defer s.cancel()
	if e := nextEvent(t, s); e.kind != "connected" {
		t.Fatal(e)
	}
	if e := nextEvent(t, s); e.text != "TLS ready: " {
		t.Fatal(e)
	}
	cmd, _ := frameCommand("look")
	if !s.send(cmd) {
		t.Fatal("queue unavailable")
	}
	if got := <-server; got != "look\r\n" {
		t.Fatal(got)
	}
}
func TestTLSRejectsUntrustedCertificateWithoutPlainRetry(t *testing.T) {
	l, w := tcpWorld(t)
	w.TLS = true
	cert, _ := localCert(t)
	attempts := make(chan bool, 1)
	go func() {
		tcp := l.(*net.TCPListener)
		tcp.SetDeadline(time.Now().Add(4 * time.Second))
		c, e := tcp.Accept()
		if e != nil {
			attempts <- false
			return
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		secure := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
		rejected := secure.Handshake() != nil
		c.Close()
		tcp.SetDeadline(time.Now().Add(250 * time.Millisecond))
		next, e := tcp.Accept()
		if e == nil {
			next.Close()
		}
		attempts <- rejected && e != nil
	}()
	s := openLink(w, x509.NewCertPool())
	defer s.cancel()
	if e := nextEvent(t, s); e.kind != "tls-failed" {
		t.Fatal(e)
	}
	if !<-attempts {
		t.Fatal("expected failed handshake and no fallback TCP connection")
	}
}
func TestEntwareBundleExtendsTrustWithoutDroppingExistingRoots(t *testing.T) {
	cert, roots := localCert(t)
	other, _ := localCert(t)
	path := filepath.Join(t.TempDir(), "ca-certificates.crt")
	if e := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: other.Certificate[0]}), 0600); e != nil {
		t.Fatal(e)
	}
	pool := withTrustBundle(roots, path)
	for _, der := range [][]byte{cert.Certificate[0], other.Certificate[0]} {
		crt, e := x509.ParseCertificate(der)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = crt.Verify(x509.VerifyOptions{Roots: pool, DNSName: "127.0.0.1"}); e != nil {
			t.Fatal(e)
		}
	}
	if got := withTrustBundle(nil, path+".missing"); got != nil {
		t.Fatal("nonexistent bundle should preserve default roots")
	}
}
func TestVerifiedTLSRejectsWrongName(t *testing.T) {
	l, w := tcpWorld(t)
	w.Host = "localhost"
	w.TLS = true
	cert, roots := localCert(t)
	go func() {
		c, e := tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{cert}}).Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		io.WriteString(c, "must not be accepted")
	}()
	s := openLink(w, roots)
	defer s.cancel()
	if e := nextEvent(t, s); e.kind != "tls-failed" {
		t.Fatal(e)
	}
}
func TestCancelClosesIdleSocket(t *testing.T) {
	l, w := tcpWorld(t)
	peer := make(chan net.Conn, 1)
	go func() { c, _ := l.Accept(); peer <- c }()
	s := openLink(w, nil)
	defer s.cancel()
	if nextEvent(t, s).kind != "connected" {
		t.Fatal("not connected")
	}
	c := <-peer
	defer c.Close()
	s.cancel()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, e := c.Read(make([]byte, 1))
	if e != io.EOF {
		t.Fatalf("want EOF: %v", e)
	}
	// Explicit cancellation must let every link goroutine relinquish the session.
	select {
	case <-s.done:
	case <-time.After(time.Second):
		t.Fatal(context.DeadlineExceeded)
	}
}
