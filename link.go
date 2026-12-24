package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"
)

type world struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	TLS  bool   `json:"tls"`
}

type wireEvent struct{ kind, text string }
type link struct {
	events   chan wireEvent
	commands chan []byte
	done     chan struct{}
	cancel   context.CancelFunc
}

func (s *link) send(frame []byte) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.commands <- frame:
		return true
	default:
		return false
	}
}

func openLink(w world, roots *x509.CertPool) *link {
	ctx, cancel := context.WithCancel(context.Background())
	s := &link{events: make(chan wireEvent, 16), commands: make(chan []byte, 1), done: make(chan struct{}), cancel: cancel}
	go s.run(ctx, w, roots)
	return s
}

// Leaven's Entware can keep its system CA bundle outside Go's default
// search paths. Respect explicitly configured Go trust settings, and never
// install certificates or allow a world to change trusted roots.
func withTrustBundle(roots *x509.CertPool, path string) *x509.CertPool {
	f, err := os.Open(path)
	if err != nil {
		return roots
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return roots
	}
	const bound = 4 * 1024 * 1024
	pem, err := io.ReadAll(io.LimitReader(f, bound+1))
	if err != nil || len(pem) > bound {
		return roots
	}
	original := roots
	if roots == nil {
		roots, _ = x509.SystemCertPool()
	} else {
		roots = roots.Clone()
	}
	if roots == nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pem) {
		return original
	}
	return roots
}

func (s *link) run(ctx context.Context, w world, roots *x509.CertPool) {
	defer close(s.done)
	defer close(s.events)
	defer func() {
		select {
		case frame := <-s.commands:
			clear(frame)
		default:
		}
	}()
	publish := func(kind, text string) bool {
		select {
		case s.events <- wireEvent{kind, text}:
			return true
		case <-ctx.Done():
			return false
		}
	}
	dialing, stopDial := context.WithTimeout(ctx, 12*time.Second)
	defer stopDial()
	var dial net.Dialer
	raw, err := dial.DialContext(dialing, "tcp", net.JoinHostPort(w.Host, strconv.Itoa(w.Port)))
	if err != nil {
		publish("connect-failed", "")
		return
	}
	defer raw.Close()
	stopClose := context.AfterFunc(ctx, func() { raw.Close() })
	defer stopClose()
	var c net.Conn = raw
	if w.TLS {
		if roots == nil && runtime.GOOS == "linux" && os.Getenv("SSL_CERT_FILE") == "" && os.Getenv("SSL_CERT_DIR") == "" {
			roots = withTrustBundle(nil, "/opt/etc/ssl/certs/ca-certificates.crt")
		}
		secure := tls.Client(raw, &tls.Config{ServerName: w.Host, RootCAs: roots, MinVersion: tls.VersionTLS12})
		if secure.HandshakeContext(dialing) != nil {
			publish("tls-failed", "")
			return
		}
		c = secure
	}
	stopDial()
	if !publish("connected", "") {
		return
	}
	ioCtx, stopIO := context.WithCancel(ctx)
	var writes sync.Mutex
	write := func(b []byte) error {
		if err := c.SetWriteDeadline(time.Now().Add(4 * time.Second)); err != nil {
			return err
		}
		n, err := c.Write(b)
		if err == nil && n != len(b) {
			return io.ErrShortWrite
		}
		return err
	}
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		for {
			select {
			case <-ioCtx.Done():
				return
			case frame := <-s.commands:
				if ioCtx.Err() != nil {
					clear(frame)
					return
				}
				// Serialize the successful local socket write and its event with
				// text publication. An immediate reply must not overtake "sent".
				writes.Lock()
				err := write(frame)
				clear(frame)
				accepted := err == nil && publish("sent", "")
				writes.Unlock()
				if err != nil {
					publish("send-failed", "")
					raw.Close()
					return
				}
				if !accepted {
					return
				}
			}
		}
	}()
	var p decoder
	var buf [4096]byte
	terminal := "closed"
	for {
		n, e := c.Read(buf[:])
		if n > 0 {
			text, reply := p.feed(buf[:n])
			if len(text) > 0 {
				writes.Lock()
				ok := publish("text", string(text))
				writes.Unlock()
				if !ok {
					break
				}
			}
			if len(reply) > 0 {
				writes.Lock()
				err := write(reply)
				writes.Unlock()
				if err != nil {
					terminal = "read-failed"
					break
				}
			}
		}
		if e != nil {
			if e != io.EOF {
				terminal = "read-failed"
			}
			break
		}
	}
	stopIO()
	raw.Close()
	<-writerDone
	publish(terminal, "")
}
