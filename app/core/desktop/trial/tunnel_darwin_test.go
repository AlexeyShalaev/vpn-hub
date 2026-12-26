//go:build trial

package trial

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/iphone"
	"golang.org/x/sys/unix"
)

// TestTunnelOfAnIPhone runs what the VPN extension of an iPhone runs, on an interface that is made here like iOS makes
// it there. A simulator has no VPN. Only the made-up addresses of the VPN lead into the interface, so the network of this
// Mac stays as it is. Needs root.
func TestTunnelOfAnIPhone(t *testing.T) {
	if os.Getenv("TUNNEL") == "" {
		t.Skip("only by its name, see app-ios.yml")
	}
	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	way := func(proto, port string) string {
		return fmt.Sprintf(`{"proto": %q, "state": "ready", "core": {"type": "ss", "server": "127.0.0.1", "port": %s,
			"cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}`, proto, port, password)
	}
	number, _ := strconv.Atoi(port)
	first := openWire(t, "tcp4", number)
	hub := openHub(t, "127.0.0.1", strconv.Itoa(first.port))
	oslo := func(ways ...string) {
		hub.more.Store(`, {"id": "s2", "name": "Осло", "state": "ready", "connections": [` + strings.Join(ways, ", ") + `]}`)
	}
	oslo(way("outline", port))

	phone, err := iphone.Open(t.TempDir(), "1.0.0", "iOS 26.0")
	must(t, err)
	call := func(method string, args any) string {
		t.Helper()
		question, _ := json.Marshal(args)
		answer, err := phone.Call(method, string(question))
		must(t, err)
		var text string
		_ = json.Unmarshal([]byte(answer), &text)
		return text
	}
	choose := func(server string) {
		t.Helper()
		call("save", fmt.Sprintf(`{"hubs": [{"id": "h1", "url": %q, "token": "x", "server": %q}], "active": "h1", "lan": true, "lists": ["banks", "gov", "ru"]}`, hub.URL, server))
	}
	choose("")
	if got := call("refresh", "h1"); got != "updated" {
		t.Fatal(got)
	}

	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, 2)
	must(t, err)
	defer unix.Close(fd)
	info := &unix.CtlInfo{}
	copy(info.Name[:], "com.apple.net.utun_control")
	must(t, unix.IoctlCtlInfo(fd, info))
	must(t, unix.Connect(fd, &unix.SockaddrCtl{ID: info.Id}))
	name, err := unix.GetsockoptString(fd, 2, 2)
	must(t, err)
	found, err := net.InterfaceByIndex(defaultCard(t))
	must(t, err)
	must(t, phone.Prepare(found.Name))
	run(t, "ifconfig", name, iphone.Address(), iphone.DNS(), "mtu", strconv.Itoa(iphone.MTU), "up")
	run(t, "ifconfig", name, "inet6", iphone.Address6(), "prefixlen", strconv.Itoa(iphone.Shift6))
	run(t, "route", "-n", "add", "-net", "198.18.0.0/16", "-interface", name)
	run(t, "route", "-n", "add", "-inet6", "2001:db8::/32", "-interface", name)
	must(t, phone.Start())

	dialer := &net.Dialer{Timeout: 10 * time.Second, Resolver: &net.Resolver{PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var any net.Dialer
			return any.DialContext(ctx, "udp4", net.JoinHostPort(iphone.DNS(), "53"))
		}}}
	client := http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", address)
		}}}
	opens := func(limit time.Duration) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			before := server.count("example.com")
			answer, err := client.Get("https://example.com")
			if err == nil {
				answer.Body.Close()
				if answer.StatusCode == 200 && server.count("example.com") > before {
					t.Logf("through the VPN after %.1f s", time.Since(started).Seconds())
					return
				}
			}
			if time.Since(started) > limit {
				t.Fatalf("not through the VPN: %v\n%s\n%s", err, call("status", nil), call("journal", nil))
			}
		}
	}
	memory := func(when string) {
		size, _ := strconv.Atoi(strings.TrimSpace(output("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid()))))
		t.Logf("%s: %d MB with the server and the test", when, size>>10)
	}
	opens(20 * time.Second)
	memory("on")

	for site, through := range map[string]bool{"https://ya.ru/robots.txt": false, "https://4pda.ru/": true} { // the second is closed in Russia
		host := strings.Split(site, "/")[2]
		before := server.count(host)
		answer, err := client.Get(site)
		if err == nil {
			answer.Body.Close()
		}
		if used := server.count(host) > before; used != through || (err != nil && !through) {
			t.Errorf("%s: %v, through the VPN: %v", host, err, used)
		}
	}

	answer, err := client.Get("http://" + speedSite + "/")
	must(t, err)
	started := time.Now()
	n, err := io.Copy(io.Discard, answer.Body)
	answer.Body.Close()
	t.Logf("%.0f Mbit/s %v", float64(n)*8/1e6/time.Since(started).Seconds(), err)
	memory("after loading")

	// the VPN takes a connection over IPv6 and closes it at once: a program then goes on with IPv4 instead of waiting
	started = time.Now()
	if conn, err := net.DialTimeout("tcp6", "[2001:db8::1]:443", 5*time.Second); err == nil {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if n, err := conn.Read(make([]byte, 1)); n > 0 || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Error("IPv6 is open:", n, err)
		}
		conn.Close()
	}
	if time.Since(started) > 4*time.Second {
		t.Error("IPv6 is not refused but waits")
	}

	phone.NetworkChanged("") // no network, and back
	phone.NetworkChanged(found.Name)
	opens(20 * time.Second)

	first.cut.Store(true)
	started = time.Now()
	opens(20 * time.Second)
	if took := time.Since(started); took > 15*time.Second {
		t.Errorf("the next server after %.1f s", took.Seconds())
	}
	memory("after a move")

	// three connections that do not answer: the one that works comes only with the next set
	oslo(way("xray", "9"), way("outline", "9"), way("awg", "9"), way("hysteria2", port))
	choose("s2")
	if got := call("refresh", "h1"); got != "updated" {
		t.Error(got)
	}
	opens(2 * time.Minute) // after the first three have been given up

	hub.revoked.Store(true)
	if got := call("refresh", "h1"); got != "revoked" || !strings.Contains(call("status", nil), `"error":"no_hub"`) {
		t.Error("revoked:", got, call("status", nil))
	}
	phone.Stop()
	if got := call("status", nil); !strings.Contains(got, `"state":"off"`) || !strings.Contains(got, `"error":""`) {
		t.Error("off:", got)
	}
	t.Log(call("journal", nil))
}
