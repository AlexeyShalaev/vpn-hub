//go:build trial

package trial

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/shadowsocks/core"
	"github.com/metacubex/mihomo/transport/socks5"
)

const (
	password = "trial"
	nobody   = "9.9.9.9"  // nothing else here talks to it
	noApple  = "9.9.9.10" // the same for knock.swift
	secret   = "secret-"  // names that start so are known only to this test

	timeServer = "162.159.200.1:123" // the server of the trial answers for it: the real one is not always there for GitHub
)

// vpnServer is a Shadowsocks server on this computer. Its own way out is bound to the network card, so what
// it sends does not enter the VPN again.
type vpnServer struct {
	card int
	exit string // or the program that opens connections for it, see lock_test.go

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
	s.listener, s.conns = listener, map[net.Conn]bool{}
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
	s.forward(raw, conn, target.String())
}

func (s *vpnServer) note(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]int{}
	}
	s.seen[what]++
}

// forward joins a connection of a client with its target. raw is what it arrived through.
func (s *vpnServer) forward(raw, conn net.Conn, target string) {
	defer raw.Close()
	host, _, _ := net.SplitHostPort(target)
	s.note(host)
	if host == speedSite {
		speed(conn)
		return
	}
	out, err := s.dial(target)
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

// pastTheVPN binds a connection to the network card. A server without a card is tried without a VPN.
func (s *vpnServer) pastTheVPN(_, _ string, c syscall.RawConn) (err error) {
	if s.card != 0 {
		_ = c.Control(func(fd uintptr) { err = bindTo(fd, s.card) })
	}
	return err
}

// dial tries again soon: some connections from the computers of GitHub to the internet get no answer at all, and
// the next one opens at once. The program under test sees one connection.
func (s *vpnServer) dial(target string) (conn net.Conn, err error) {
	for range 4 {
		started := time.Now()
		if conn, err = s.dialOnce(target); err == nil || time.Since(started) < time.Second {
			return conn, err
		}
		fmt.Println("the server of the trial got no answer from the internet:", target, err)
	}
	return nil, err
}

func (s *vpnServer) dialOnce(target string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 2500 * time.Millisecond, Control: s.pastTheVPN}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	if s.exit != "" {
		return s.throughExit(target)
	}
	if host == "10.0.2.2" { // how an emulated phone calls this computer
		host = "127.0.0.1"
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() { // the cover site of the trial, see openOthers
		dialer.Control = nil
	} else if ip == nil {
		if host, err = resolve(&dialer, host); err != nil {
			return nil, err
		}
	}
	return dialer.Dial("tcp4", net.JoinHostPort(host, port))
}

func (s *vpnServer) throughExit(target string) (net.Conn, error) {
	if strings.HasPrefix(target, nobody+":") || strings.HasPrefix(target, noApple+":") {
		return nil, errors.New("nobody is there")
	}
	// Nobody opens these names. But a new run of the service gives the same addresses to other names, and a program of the
	// system may still try an old one. The app would ask the network for the name then: the exit passes for another VPN.
	if strings.HasPrefix(target, secret) {
		fmt.Println("the server of the trial refuses an address from before:", target)
		return nil, errors.New("nobody opens that")
	}
	conn, err := net.Dial("tcp4", s.exit)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	_, _ = io.WriteString(conn, target+"\n")
	if _, err := conn.Read(make([]byte, 1)); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", target, err)
	}
	return conn, conn.SetDeadline(time.Time{})
}

// resolve asks over https: the VPN closes the usual way of DNS for every program.
func resolve(dialer *net.Dialer, host string) (string, error) {
	client := http.Client{Timeout: dialer.Timeout, Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}}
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

func (s *vpnServer) resolve(host string) (string, error) {
	return resolve(&net.Dialer{Timeout: 10 * time.Second, Control: s.pastTheVPN}, host)
}

var flows sync.Map // who talks with whom over UDP → net.Conn

// sendUDP sends one packet from the network card and gives every answer back.
func (s *vpnServer) sendUDP(flow, target string, data []byte, answer func([]byte, net.Addr)) {
	s.note("udp " + target)
	if strings.HasSuffix(target, ":53") { // the VPN takes the usual DNS from every program here, this server included
		question := bytes.Clone(data)
		go func() {
			if reply, err := s.ask(question); err == nil {
				to, _ := net.ResolveUDPAddr("udp4", target)
				answer(reply, to)
			}
		}()
		return
	}
	if target == timeServer {
		to, _ := net.ResolveUDPAddr("udp4", target)
		go answer(make([]byte, 48), to)
		return
	}
	if conn, ok := flows.Load(flow); ok {
		_, _ = conn.(net.Conn).Write(data)
		return
	}
	dialer := net.Dialer{Control: s.pastTheVPN}
	conn, err := dialer.Dial("udp4", target)
	if err != nil {
		return
	}
	flows.Store(flow, conn)
	_, _ = conn.Write(data)
	go func() {
		defer conn.Close()
		defer flows.Delete(flow)
		buffer := make([]byte, 2048)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
			n, err := conn.Read(buffer)
			if err != nil {
				return
			}
			answer(buffer[:n], conn.RemoteAddr())
		}
	}()
}

// ask sends a question of DNS over https.
func (s *vpnServer) ask(question []byte) ([]byte, error) {
	dialer := net.Dialer{Timeout: 10 * time.Second, Control: s.pastTheVPN}
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}}
	reply, err := client.Post("https://1.1.1.1/dns-query", "application/dns-message", bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	defer reply.Body.Close()
	return io.ReadAll(reply.Body)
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

func (s *vpnServer) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = nil
}

func (s *vpnServer) countAll() (all int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, count := range s.seen {
		all += count
	}
	return all
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := prepared(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func output(name string, args ...string) string {
	out, _ := prepared(name, args...).CombinedOutput()
	return string(out)
}

const patience = 5 * time.Minute // a slow phone needs two of them to start

// prepared gives a command to run. The program that talks to a phone waits forever when the emulator has died, and so would
// every one after it: then nothing is left to try.
func prepared(name string, args ...string) *exec.Cmd {
	if name != "adb" {
		return exec.Command(name, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	command := exec.CommandContext(ctx, name, args...)
	command.WaitDelay = time.Second
	command.Cancel = func() error {
		cancel()
		panic(fmt.Sprintf("the phone is dead: no answer to adb %v in %v", args, patience))
	}
	return command
}

// patiently opens a site that has to go past the VPN. Some connections of these computers get no answer from the
// internet, so silence is asked again. The caller counts what came through the server over all tries: a site that goes
// the wrong way once fails at any of them.
func patiently(t *testing.T, visit func() (code, address string)) (code, address string) {
	t.Helper()
	for try := 1; ; try++ {
		if code, address = visit(); code != "000" || try == 3 {
			return code, address
		}
		t.Logf("no answer from the internet, try %d", try)
	}
}

// answered is "200" for a refusal of the site itself too: a big site now and then turns away the computers of GitHub.
// It has shown its certificate, so the way to it works, and that is what the trial is about.
func answered(site, code string) string {
	if strings.HasPrefix(site, "https://") && (code == "403" || code == "429" || code == "503") {
		return "200"
	}
	return code
}
