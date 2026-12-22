//go:build windows && trial

// Package trial tries the installed app on a real Windows: it plays the window, the hub and the VPN server.
// It changes the network of the computer, so it runs only in .github/workflows/app-windows.yml.
package trial

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math/bits"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/shadowsocks/core"
	"github.com/metacubex/mihomo/transport/socks5"
	"golang.org/x/sys/windows"
)

var program = filepath.Join(os.Getenv("ProgramFiles"), "VPN Hub")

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
			const unicastInterface = 31 // takes the number in the network order of bytes
			index := bits.ReverseBytes32(uint32(s.card))
			err = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, unicastInterface, int(int32(index)))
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

// window talks to the service like the real window does.
type window struct {
	t       *testing.T
	helper  *exec.Cmd
	in      io.Writer
	answers *bufio.Scanner
	id      int
}

func openWindow(t *testing.T) *window {
	t.Helper()
	helper := exec.Command(filepath.Join(program, "vpnhub-service.exe"), "bridge")
	in, err := helper.StdinPipe()
	must(t, err)
	out, err := helper.StdoutPipe()
	must(t, err)
	must(t, helper.Start())
	t.Cleanup(func() { in.Close(); _ = helper.Wait() })
	answers := bufio.NewScanner(out)
	answers.Buffer(nil, 32<<20)
	return &window{t: t, helper: helper, in: in, answers: answers}
}

func (w *window) try(method string, args any) (json.RawMessage, string) {
	w.t.Helper()
	w.id++
	text, _ := json.Marshal(map[string]any{"id": w.id, "method": method, "args": args})
	_, _ = w.in.Write(append(text, '\n'))
	late := time.AfterFunc(45*time.Second, func() { _ = w.helper.Process.Kill() })
	defer late.Stop()
	if !w.answers.Scan() {
		w.t.Fatal(method, ": the helper has ended")
	}
	var got struct {
		Result json.RawMessage
		Error  string
	}
	must(w.t, json.Unmarshal(w.answers.Bytes(), &got))
	return got.Result, got.Error
}

func (w *window) ask(method string, args any) json.RawMessage {
	w.t.Helper()
	got, err := w.try(method, args)
	if err != "" {
		w.t.Fatal(method, ": ", err)
	}
	return got
}

type status struct {
	State, Error string
	Core         struct {
		Health string
		Chain  []string
	}
}

func (w *window) status() (out status) {
	w.t.Helper()
	got, err := w.try("status", nil)
	if err != "" {
		out.Error = err
		return out
	}
	var text string
	must(w.t, json.Unmarshal(got, &text))
	must(w.t, json.Unmarshal([]byte(text), &out))
	return out
}

func (w *window) until(what string, ok func(status) bool) {
	w.t.Helper()
	started := time.Now()
	for time.Since(started) < 40*time.Second {
		if ok(w.status()) {
			w.t.Logf("%s after %.1f s", what, time.Since(started).Seconds())
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	w.t.Fatalf("not %s: %+v", what, w.status())
}

func working(s status) bool { return s.State == "on" && s.Error == "" && s.Core.Health == "ok" }

// curl is another program of this computer. It gives the code of the answer and the address it saw.
func curl(site string) (code, address string) {
	out, _ := exec.Command("curl.exe", "-4", "-s", "-m", "12", "-o", "NUL", "-w", "%{http_code} %{remote_ip}", site).Output()
	code, address, _ = strings.Cut(strings.TrimSpace(string(out)), " ")
	return code, address
}

// own is the same from this program, always over a new connection.
func own(site string) string {
	client := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	answer, err := client.Get(site)
	if err != nil {
		return err.Error()
	}
	answer.Body.Close()
	return fmt.Sprint(answer.StatusCode)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	command := exec.Command(name, args...)
	for _, value := range os.Environ() { // PowerShell 5 fails with the modules of PowerShell 7
		if !strings.HasPrefix(strings.ToUpper(value), "PSMODULEPATH=") {
			command.Env = append(command.Env, value)
		}
	}
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func shot(t *testing.T, name string, clicks ...string) {
	t.Helper()
	out, err := exec.Command("powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "shot.ps1", name}, clicks...)...).CombinedOutput()
	if err != nil {
		t.Errorf("shot %s: %v\n%s", name, err, out)
	}
}

func TestInstalledApp(t *testing.T) {
	whole := t
	card := defaultCard(t)
	server := &vpnServer{card: card}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)

	hub := openHub(t, port)

	w := openWindow(t)
	choices := map[string]any{
		"hubs":   []any{map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
		"active": "hub-trial", "lan": true, "language": "ru",
	}
	save := func(name string, value any) {
		w.t.Helper()
		choices[name] = value
		text, _ := json.Marshal(choices)
		w.ask("save", string(text))
	}
	again := func() {
		w.t.Helper()
		w.ask("restart", nil)
		time.Sleep(3 * time.Second)
		w.until("on", working)
	}

	part := func(name string, run func(t *testing.T)) {
		t.Run(name, func(sub *testing.T) {
			w.t = sub
			defer func() { w.t = t }()
			run(sub)
		})
	}

	t.Logf("device: %s", w.ask("device", nil))
	if got := w.status(); got.State != "off" || got.Error != "" {
		t.Errorf("a fresh installation: %+v", got)
	}
	startWindow(t)
	shot(t, "1-first-start")
	closeWindow(t)
	if windows := run(t, "tasklist", "/FI", "IMAGENAME eq vpnhub.exe"); !strings.Contains(windows, "vpnhub.exe") {
		t.Error("the cross must leave the icon next to the clock")
	}
	startWindow(t)
	shot(t, "1-opened-again")

	// the whole way of a person: the link of the panel, the confirmation, the switch
	part("a link of the panel", func(t *testing.T) {
		openLink(t, "vpnhub://pair?url="+url.QueryEscape(hub.URL)+"&code=ABCD2345")
		shot(t, "1-link")
		shot(t, "1-connected", confirm)
		if got := string(w.ask("read", "state")); !strings.Contains(got, "token-of-the-invitation") {
			t.Error("not connected by the link:", got)
		}
		shot(t, "1-home", proceed, bigSwitch)
		w.until("on", working)
		w.ask("stop", nil)
	})
	run(t, "taskkill", "/F", "/IM", "vpnhub.exe")

	save("active", "hub-trial")
	if got := string(w.ask("refresh", "hub-trial")); got != `"updated"` {
		t.Fatal(got)
	}
	if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
		t.Fatal("the internet of this computer does not work before the test:", code, ip)
	}
	startWindow(t)
	shot(t, "2-off")

	w.ask("start", nil)
	w.until("on", working)
	shot(t, "3-on")
	if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("example.com") == 0 {
		t.Error("past the VPN:", code, ip, server.count("example.com"))
	}
	if out := run(t, "nslookup", "www.wikipedia.org", "8.8.8.8"); !strings.Contains(out, "198.18.") {
		t.Error("DNS went past the VPN:", out)
	}
	if got := string(w.ask("probe", map[string]string{"hub": "hub-trial", "name": "s1/outline"})); !strings.Contains(got, "ms") {
		t.Error("probe:", got)
	}

	part("programs", func(t *testing.T) {
		save("apps", []string{"curl.exe"})
		again()
		before := server.count("www.python.org")
		if code, _ := curl("https://www.python.org"); code != "200" || server.count("www.python.org") != before {
			t.Error("curl must go past the VPN:", code, server.count("www.python.org")-before)
		}
		if got := own("https://www.python.org"); got != "200" || server.count("www.python.org") == before {
			t.Error("the others must use the VPN:", got)
		}
		save("vpnApps", []string{"curl.exe"})
		save("onlyApps", true)
		again()
		before = server.count("www.python.org")
		if got := own("https://www.python.org"); got != "200" || server.count("www.python.org") != before {
			t.Error("the others must go past the VPN:", got)
		}
		if code, _ := curl("https://www.python.org"); code != "200" || server.count("www.python.org") == before {
			t.Error("curl must use the VPN:", code)
		}
		save("onlyApps", false)
		save("apps", []string{})
	})

	part("sites", func(t *testing.T) {
		save("sites", []string{"python.org"})
		again()
		before := server.count("www.python.org")
		if code, _ := curl("https://www.python.org"); code != "200" || server.count("www.python.org") != before {
			t.Error("the site must go past the VPN:", code)
		}
		save("sites", []string{})
		again()
	})

	part("nothing leaks when the server is silent", func(t *testing.T) {
		server.close()
		for _, site := range []string{"https://example.com", "https://1.1.1.1", "http://93.184.215.14"} {
			if code, _ := curl(site); code != "000" {
				t.Error("open:", site, code)
			}
		}
		_, err := server.open(address)
		must(t, err)
		w.until("on again", working)
	})

	part("the network goes away and comes back", func(t *testing.T) {
		run(t, "powershell", "-NoProfile", "-Command", fmt.Sprintf(
			"Get-NetAdapter -InterfaceIndex %d | Disable-NetAdapter -Confirm:$false; Start-Sleep 8; Get-NetAdapter -InterfaceIndex %d | Enable-NetAdapter", card, card))
		started := time.Now()
		for { // the address of the network card comes back in a few seconds
			if code, ip := curl("https://example.com"); code == "200" && strings.HasPrefix(ip, "198.18.") {
				t.Logf("the internet is back after %.1f s", time.Since(started).Seconds())
				break
			}
			if time.Since(started) > 60*time.Second {
				t.Fatalf("no internet: %+v", w.status())
			}
			time.Sleep(time.Second)
		}
		w.until("on again", working)
	})

	part("a crash of the service", func(t *testing.T) {
		pid := regexp.MustCompile(`PID\s+: (\d+)`).FindStringSubmatch(run(t, "sc.exe", "queryex", "VPNHub"))
		run(t, "taskkill", "/F", "/PID", pid[1])
		time.Sleep(time.Second)
		w.until("on again", working)
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
			t.Error(code, ip)
		}
	})

	part("an update with the VPN on", func(t *testing.T) {
		run(t, os.Getenv("SETUP"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
		*w = *openWindow(whole) // the setup has closed the helper together with the window
		w.t = t
		w.until("on again", working)
		startWindow(t)
		shot(t, "4-after-update")
		shot(t, "4-past-the-vpn", pastTheVPN)
		run(t, "taskkill", "/F", "/IM", "vpnhub.exe")
		startWindow(t)
		shot(t, "4-settings", settings)
		shot(t, "4-settings-end", "wheel:-3000")
	})

	part("a person without the rights of an administrator", func(t *testing.T) {
		out := run(t, "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "limited.ps1", program)
		if !strings.Contains(out, `"version"`) || !strings.Contains(out, "STORE CLOSED") {
			t.Error(out)
		}
	})

	part("the hub takes the keys away", func(t *testing.T) {
		hub.revoked.Store(true)
		if got := string(w.ask("refresh", "hub-trial")); got != `"revoked"` {
			t.Error(got)
		}
		w.until("closed", func(s status) bool { return s.State == "on" && s.Error == "no_hub" })
		shot(t, "5-revoked", back)
		hub.revoked.Store(false)
		w.ask("refresh", "hub-trial")
		w.until("on again", working)
	})

	w.ask("stop", nil)
	w.until("off", func(s status) bool { return s.State == "off" && s.Error == "" })
	if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
		t.Error("the internet is not back:", code, ip)
	}
	if defaultCard(t) != card {
		t.Error("the way to the internet is not the same as before")
	}

	events := ""
	must(t, json.Unmarshal(w.ask("journal", nil), &events))
	if !strings.Contains(events, "started") || !strings.Contains(events, "s1/outline: ok") {
		t.Error("the journal is empty:", events)
	}
	if t.Failed() { // the removal deletes it
		t.Logf("journal:\n%s", events)
		text, _ := os.ReadFile(filepath.Join(os.Getenv("ProgramData"), "VPN Hub", "service.log"))
		t.Logf("log of the service:\n%s", text)
	}

	part("removal with the VPN on", func(t *testing.T) {
		w.ask("start", nil)
		w.until("on", working)
		startWindow(t)
		run(t, filepath.Join(program, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
		for range 30 {
			if _, err := os.Stat(program); err != nil {
				break
			}
			time.Sleep(time.Second)
		}
		for _, path := range []string{program, filepath.Join(os.Getenv("ProgramData"), "VPN Hub")} {
			if _, err := os.Stat(path); err == nil {
				t.Error("left behind:", path)
			}
		}
		if err := exec.Command("sc.exe", "query", "VPNHub").Run(); err == nil {
			t.Error("the service is left behind")
		}
		if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
			t.Error("the internet is not back:", code, ip)
		}
	})
}

// places in the window
const (
	pastTheVPN, settings, bigSwitch = "220,761", "392,59", "220,385"
	confirm, proceed, back          = "220,717", "220,773", "36,57"
)

func openLink(t *testing.T, link string) {
	t.Helper()
	run(t, "rundll32", "url.dll,FileProtocolHandler", link)
	time.Sleep(3 * time.Second)
}

func trust(t *testing.T, authority string) {
	t.Helper()
	run(t, "certutil", "-f", "-addstore", "Root", authority)
}

func startWindow(t *testing.T) {
	t.Helper()
	must(t, exec.Command(filepath.Join(program, "vpnhub.exe")).Start())
	time.Sleep(6 * time.Second)
}

func closeWindow(t *testing.T) {
	t.Helper()
	run(t, "taskkill", "/IM", "vpnhub.exe") // politely, like the cross in the corner
	time.Sleep(time.Second)
}

func defaultCard(t *testing.T) int {
	t.Helper()
	conn, err := net.Dial("udp4", "1.1.1.1:443")
	must(t, err)
	defer conn.Close()
	mine := conn.LocalAddr().(*net.UDPAddr).IP
	cards, _ := net.Interfaces()
	for _, card := range cards {
		addresses, _ := card.Addrs()
		for _, a := range addresses {
			if ip, ok := a.(*net.IPNet); ok && ip.IP.Equal(mine) {
				return card.Index
			}
		}
	}
	t.Fatal("no network")
	return 0
}
