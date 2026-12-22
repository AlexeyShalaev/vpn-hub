//go:build trial

package trial

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/shadowsocks/core"
	"github.com/metacubex/mihomo/transport/socks5"
)

const password = "trial"

// vpnServer is a Shadowsocks server on this computer. Its own way out is bound to the network card, so what
// it sends does not enter the VPN again.
type vpnServer struct {
	card int

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]bool
	seen     map[string]int
}

func (s *vpnServer) open(address string) (string, error) {
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.listener, s.conns, s.seen = listener, map[net.Conn]bool{}, map[string]int{}
	s.mu.Unlock()
	cipher, err := core.PickCipher("chacha20-ietf-poly1305", nil, password)
	if err != nil {
		return "", err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns[conn] = true
			s.mu.Unlock()
			go s.relay(conn, cipher.StreamConn(conn))
		}
	}()
	return listener.Addr().String(), nil
}

func (s *vpnServer) relay(raw, conn net.Conn) {
	defer raw.Close()
	target, err := socks5.ReadAddr(conn, make([]byte, socks5.MaxAddrLen))
	if err != nil {
		return
	}
	host, _, _ := net.SplitHostPort(target.String())
	s.mu.Lock()
	s.seen[host]++
	s.mu.Unlock()
	out, err := s.dial(target.String())
	if err != nil {
		return
	}
	defer out.Close()
	go func() {
		_, _ = io.Copy(out, conn)
		out.Close()
	}()
	_, _ = io.Copy(conn, out)
}

func (s *vpnServer) dial(target string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 10 * time.Second, Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		_ = c.Control(func(fd uintptr) {
			err = bindTo(fd, s.card)
		})
		return err
	}}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) == nil {
		if host, err = resolve(&dialer, host); err != nil {
			return nil, err
		}
	}
	return dialer.Dial("tcp4", net.JoinHostPort(host, port))
}

// resolve asks over https: the VPN closes the usual way of DNS for every program.
func resolve(dialer *net.Dialer, host string) (string, error) {
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}}
	question, _ := http.NewRequest(http.MethodGet, "https://1.1.1.1/dns-query?type=A&name="+host, nil)
	question.Header.Set("Accept", "application/dns-json")
	answer, err := client.Do(question)
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	var got struct {
		Answer []struct {
			Type int
			Data string
		}
	}
	if err := json.NewDecoder(answer.Body).Decode(&got); err != nil {
		return "", err
	}
	for _, record := range got.Answer {
		if record.Type == 1 {
			return record.Data, nil
		}
	}
	return "", fmt.Errorf("no address of %s", host)
}

func (s *vpnServer) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listener.Close()
	for conn := range s.conns {
		conn.Close()
	}
}

func (s *vpnServer) count(host string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[host]
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func output(name string, args ...string) string {
	out, _ := exec.Command(name, args...).CombinedOutput()
	return string(out)
}
