//go:build !android

package core

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"golang.org/x/sys/unix"
)

// sameSource has two connections with one source. Another program holds one of them, and some UDP.
type sameSource struct {
	theirs, site, call net.Conn
	everywhere         net.PacketConn // of IPv6 and IPv4
}

// holdConnections starts the program from this file.
func holdConnections(t *testing.T, file string) (c sameSource) {
	listen := func() string {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { listener.Close() })
		return listener.Addr().String()
	}
	connect := func(network, to string, from net.Addr) net.Conn {
		dialer := net.Dialer{LocalAddr: from, Control: func(_, _ string, socket syscall.RawConn) (err error) {
			failed := socket.Control(func(fd uintptr) { err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1) })
			if failed != nil {
				return failed
			}
			return err
		}}
		conn, err := dialer.Dial(network, to)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	c.theirs = connect("tcp4", listen(), &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)})
	c.site = connect("tcp4", listen(), c.theirs.LocalAddr())
	c.call = connect("udp4", "127.0.0.1:9", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	var err error
	if c.everywhere, err = net.ListenPacket("udp", ":0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.everywhere.Close() })

	self, _ := os.ReadFile("/proc/self/exe")
	if err := os.WriteFile(file, self, 0o700); err != nil {
		t.Fatal(err)
	}
	program := exec.Command(file, "-test.run=^TestHolder$")
	program.Env = append(os.Environ(), "HOLD_THE_CONNECTION=1")
	var out bytes.Buffer
	program.Stdout, program.Stderr = &out, &out
	for _, held := range []any{c.theirs, c.call, c.everywhere} {
		copied, err := held.(interface{ File() (*os.File, error) }).File()
		if err != nil {
			t.Fatal(err)
		}
		defer copied.Close()
		program.ExtraFiles = append(program.ExtraFiles, copied)
	}
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = program.Process.Kill(); _ = program.Wait() })
	place, name := fmt.Sprintf("/proc/%d/", program.Process.Pid), []byte{}
	for started := time.Now(); strings.TrimSpace(string(name)) != filepath.Base(file); time.Sleep(10 * time.Millisecond) {
		if time.Since(started) > 10*time.Second { // it gets its own name a moment after the start
			state, _ := os.ReadFile(place + "status")
			t.Fatalf("the other program does not run: %s\n%s", state, out.String())
		}
		name, _ = os.ReadFile(place + "comm")
	}
	programs.Lock()
	programs.seen = time.Time{} // the test before has looked a moment ago
	programs.Unlock()
	return c
}

// TestHolder is the other program.
func TestHolder(t *testing.T) {
	if os.Getenv("HOLD_THE_CONNECTION") != "" {
		time.Sleep(time.Minute)
	}
}

// Linux may give one source to two connections. Only the one that a VPN program holds is a connection of another VPN.
func TestTheProgramOfAConnection(t *testing.T) {
	c := holdConnections(t, filepath.Join(t.TempDir(), "openvpn"))
	port := c.everywhere.LocalAddr().(*net.UDPAddr).Port
	far := &net.UDPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 1194}
	for name, one := range map[string]struct {
		from, to net.Addr
		want     bool
	}{
		"the connection of the VPN":         {c.theirs.LocalAddr(), c.theirs.RemoteAddr(), true},
		"a site with the same source":       {c.site.LocalAddr(), c.site.RemoteAddr(), false},
		"a closed one with the same source": {c.theirs.LocalAddr(), &net.TCPAddr{IP: far.IP, Port: 443}, false},
		"UDP of the VPN":                    {c.call.LocalAddr(), c.call.RemoteAddr(), true},
		"UDP to another address":            {c.call.LocalAddr(), far, false},
		"UDP of the VPN from all addresses": {&net.UDPAddr{IP: net.IPv4(127, 0, 0, 3), Port: port}, far, true},
		"TCP with a port of UDP":            {&net.TCPAddr{IP: net.IPv4(127, 0, 0, 3), Port: port}, &net.TCPAddr{IP: far.IP, Port: 443}, false},
		"nothing known":                     {nil, nil, false},
	} {
		if got := ofVPN(&C.Metadata{RawSrcAddr: one.from, RawDstAddr: one.to}, C.RuleMatchHelper{}); got != one.want {
			t.Errorf("%s: %v, the VPN programs: %v", name, got, vpnProcesses())
		}
	}
}

// The rules for programs must not take a site for a program that has the same source.
func TestRulesForProgramsWithTheSameSource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "player")
	c := holdConnections(t, file)
	c.theirs.Close() // they stay open there
	c.call.Close()
	for _, only := range []bool{false, true} {
		cfg, err := prepare(t.TempDir(), twoServers, asText(map[string]any{"apps": []string{file}, "onlyApps": only}))
		if err != nil {
			t.Fatal(err)
		}
		knowPrograms(cfg)
		inside, past := &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}, &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}
		cfg.Proxies[groupTop], cfg.Proxies["DIRECT"] = adapter.NewProxy(inside), adapter.NewProxy(past)
		executor.ApplyConfig(cfg, true)
		open := func(conn net.Conn, to string) {
			target := metadata(to)
			target.Type, target.RawSrcAddr, target.RawDstAddr = C.TUN, conn.LocalAddr(), conn.RemoteAddr()
			from := conn.LocalAddr().(*net.TCPAddr).AddrPort()
			target.SrcIP, target.SrcPort = from.Addr().Unmap(), from.Port()
			near, far := net.Pipe()
			near.Close()
			tunnel.Tunnel.HandleTCPConn(far, target)
		}
		open(c.theirs, "203.0.113.7:81")
		open(c.site, "203.0.113.8:81")
		program, site := past, inside
		if only {
			program, site = inside, past
		}
		if !program.heard("203.0.113.7") || program.heard("203.0.113.8") || !site.heard("203.0.113.8") {
			t.Errorf("only these programs: %v, in the VPN: %v, past it: %v", only, inside.asked, past.asked)
		}
		executor.Shutdown()
		closeProxies(forgetProxies())
	}
	call := &C.Metadata{NetWork: C.UDP, RawSrcAddr: c.call.LocalAddr(), RawDstAddr: c.call.RemoteAddr()}
	programRule{}.Match(call, C.RuleMatchHelper{})
	if call.ProcessPath != file || call.Process != "player" {
		t.Error("UDP is of", call.ProcessPath)
	}
}
