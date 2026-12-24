//go:build !android

package core

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"golang.org/x/sys/unix"
)

// Linux may give one source to two connections. Only the one that a VPN program holds is a connection of another VPN.
func TestTheProgramOfAConnection(t *testing.T) {
	if os.Getenv("HOLD_THE_CONNECTION") != "" { // the program of the other VPN, see below
		time.Sleep(time.Minute)
		return
	}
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
	theirs := connect("tcp4", listen(), &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)})
	site := connect("tcp4", listen(), theirs.LocalAddr())
	call := connect("udp4", "127.0.0.1:9", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	everywhere, err := net.ListenPacket("udp", ":0") // of IPv6 and IPv4
	if err != nil {
		t.Fatal(err)
	}
	defer everywhere.Close()

	file := filepath.Join(t.TempDir(), "openvpn")
	self, _ := os.ReadFile("/proc/self/exe")
	if err := os.WriteFile(file, self, 0o700); err != nil {
		t.Fatal(err)
	}
	program := exec.Command(file, "-test.run=^TestTheProgramOfAConnection$")
	program.Env = append(os.Environ(), "HOLD_THE_CONNECTION=1")
	for _, held := range []any{theirs, call, everywhere} {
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
	defer func() { _ = program.Process.Kill(); _ = program.Wait() }()

	port := everywhere.LocalAddr().(*net.UDPAddr).Port
	far := &net.UDPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 1194}
	for name, one := range map[string]struct {
		from, to net.Addr
		want     bool
	}{
		"the connection of the VPN":         {theirs.LocalAddr(), theirs.RemoteAddr(), true},
		"a site with the same source":       {site.LocalAddr(), site.RemoteAddr(), false},
		"a closed one with the same source": {theirs.LocalAddr(), &net.TCPAddr{IP: far.IP, Port: 443}, false},
		"UDP of the VPN":                    {call.LocalAddr(), call.RemoteAddr(), true},
		"UDP to another address":            {call.LocalAddr(), far, false},
		"UDP of the VPN from all addresses": {&net.UDPAddr{IP: net.IPv4(127, 0, 0, 3), Port: port}, far, true},
		"TCP with a port of UDP":            {&net.TCPAddr{IP: net.IPv4(127, 0, 0, 3), Port: port}, &net.TCPAddr{IP: far.IP, Port: 443}, false},
		"nothing known":                     {nil, nil, false},
	} {
		if got := ofVPN(&C.Metadata{RawSrcAddr: one.from, RawDstAddr: one.to}, C.RuleMatchHelper{}); got != one.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
