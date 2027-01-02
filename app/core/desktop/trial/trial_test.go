//go:build trial && !phone

// Package trial tries the installed app on a real computer: it plays the window, the hub and the VPN server.
// It changes the network of the computer, so it runs only on the machines of GitHub, see app-windows.yml,
// app-macos.yml and app-linux.yml in .github/workflows.
package trial

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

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
	helper := exec.Command(helperPath, "bridge")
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
	State, Error, Lock string
	Pause              int64
	Core               struct {
		Health, Beside string
		Guests         struct{ State, At string }
		Entry          string
		Chain          []string
		Others         []struct {
			Card, Name, Tunnel, Open string
			Clashes, Stops           bool
		}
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
	w.t.Fatalf("not %s: %+v\n%s", what, w.status(), strings.ReplaceAll(string(w.ask("journal", nil)), `\n`, "\n"))
}

func working(s status) bool { return s.State == "on" && s.Error == "" && s.Core.Health == "ok" }

// curl is another program of this computer. It gives the code of the answer and the address it saw.
func curl(site string, more ...string) (code, address string) {
	out, _ := exec.Command("curl", append(more, "-4", "-s", "-m", "12", "-o", os.DevNull, "-w", "%{http_code} %{remote_ip}", site)...).Output()
	code, address, _ = strings.Cut(strings.TrimSpace(string(out)), " ")
	return answered(site, code), address
}

// firewallKnowsUs tells whether Windows has a rule for the service.
func firewallKnowsUs() bool {
	rules := output("netsh", "advfirewall", "firewall", "show", "rule", "name=VPN Hub", "verbose")
	return strings.Contains(strings.ToLower(rules), "vpnhub-service.exe")
}

// own is the same from this program, always over a new connection.
func own(site string) string {
	client := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	answer, err := client.Get(site)
	if err != nil {
		return err.Error()
	}
	answer.Body.Close()
	return answered(site, fmt.Sprint(answer.StatusCode))
}

// reaches tells whether something answers there. A connection alone proves nothing: the VPN accepts it itself.
func reaches(address string) bool {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp4", address, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// clock asks a time server over UDP and tells whether it answered.
func clock() bool {
	conn, err := net.Dial("udp4", timeServer)
	if err != nil {
		return false
	}
	defer conn.Close()
	for range 3 {
		_, _ = conn.Write(append([]byte{0x1b}, make([]byte, 47)...))
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if n, err := conn.Read(make([]byte, 100)); err == nil && n >= 48 {
			return true
		}
	}
	return false
}

// loadAllTheTime is what other programs do: some open connections all the time, some keep talking over one.
func loadAllTheTime() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var all sync.WaitGroup
	for i := range 10 {
		all.Go(func() {
			dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second}}
			for ctx.Err() == nil {
				if conn, err := dialer.DialContext(ctx, "tcp4", "1.1.1.1:443"); err == nil {
					for range 1 + i%2*50 {
						if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: 1.1.1.1\r\n\r\n"); err != nil || ctx.Err() != nil {
							break
						}
						_ = conn.SetReadDeadline(time.Now().Add(time.Second))
						_, _ = conn.Read(make([]byte, 64<<10))
						time.Sleep(200 * time.Millisecond)
					}
					conn.Close()
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
	return func() { cancel(); all.Wait() }
}

func TestInstalledApp(t *testing.T) {
	whole := t
	card := defaultCard(t)
	server := &vpnServer{card: card}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)

	hub := openHub(t, "127.0.0.1", port)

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
	if !programRuns() {
		t.Error("the cross must leave the icon next to the clock")
	}
	startWindow(t)
	shot(t, "1-opened-again")

	// the whole way of a person: the link of the panel, the confirmation, the switch
	part("a link of the panel", func(t *testing.T) {
		if !strings.HasPrefix(hub.URL, "https") {
			openLink(t, "vpnhub://pair?url="+url.QueryEscape("https://127.0.0.1:9")+"&code=ABCD2345")
			shot(t, "1-link")
			return
		}
		openLink(t, "vpnhub://pair?url="+url.QueryEscape(hub.URL)+"&code=ABCD2345")
		shot(t, "1-link")
		shot(t, "1-connected", confirm)
		if got := string(w.ask("read", "state")); !strings.Contains(got, "token-of-the-invitation") {
			t.Error("not connected by the link:", got)
		}
		shot(t, "1-home", proceed, mainButton)
		w.until("on", working)
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
	})
	killProgram(t)

	save("active", "hub-trial")
	if got := string(w.ask("refresh", "hub-trial")); got != `"updated"` {
		t.Fatal(got)
	}
	if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
		t.Fatal("the internet of this computer does not work before the test:", code, ip)
	}
	udp := clock()
	startWindow(t)
	shot(t, "2-off")

	w.ask("start", nil)
	w.until("on", working)
	shot(t, "3-on")
	if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("example.com") == 0 {
		t.Error("past the VPN:", code, ip, server.count("example.com"), network(), serviceLog())
	}
	if out := run(t, "nslookup", "www.wikipedia.org", "8.8.8.8"); !strings.Contains(out, "198.18.") {
		t.Error("DNS went past the VPN:", out)
	}
	time.Sleep(time.Second) // a program that asks again and does not connect gets the real address, see refused.go
	if out := run(t, "nslookup", "www.wikipedia.org", "8.8.8.8"); strings.Contains(out, "198.18.") {
		t.Error("a program that refuses our addresses gets them anyway:", out)
	}
	before := server.countAll()
	if code, ip := curl("https://www.wikipedia.org"); code != "200" || strings.HasPrefix(ip, "198.18.") || server.countAll() == before {
		t.Error("a real address must lead through the VPN too:", code, ip, server.countAll()-before)
	}
	if t.Logf("UDP without the VPN: %v", udp); udp && clock() { // this server cannot carry it
		t.Error("UDP went past the VPN")
	}
	for last := range 2 { // the site for measuring does not always answer the computers of GitHub in time
		got := string(w.ask("probe", map[string]string{"hub": "hub-trial", "name": "s1/outline"}))
		if strings.Contains(got, "ms") {
			break
		}
		if t.Log("probe:", got, string(w.ask("journal", nil))); last == 1 {
			t.Error("the connection cannot be measured")
		}
	}

	part("speed", func(t *testing.T) {
		big := filepath.Join(t.TempDir(), "big")
		must(t, os.WriteFile(big, make([]byte, speedSize), 0o600))
		for _, way := range [][]string{{"download"}, {"upload", "-H", "Expect:", "-T", big}} {
			args := append([]string{"-4", "-s", "-m", "40", "-o", os.DevNull, "-w", "%{speed_" + way[0] + "}"}, way[1:]...)
			out, err := exec.Command("curl", append(args, "http://"+speedSite+"/")...).Output()
			rate, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
			t.Logf("%s: %.0f Mbit/s", way[0], rate*8/1e6)
			if err != nil || rate*8 < 200e6 { // the slowest machine gave more than twice as much
				t.Error("too slow:", err)
			}
		}
		held := []chan string{}
		for range 4 {
			held = append(held, download("/", "--limit-rate", "10M", "-m", "40"))
		}
		for _, one := range held {
			if got := <-one; got != wholeDownload {
				t.Error("a download that the program itself holds back:", got)
			}
		}
	})

	part("programs", func(t *testing.T) {
		save("apps", []string{curlID})
		again()
		before := server.count("www.python.org")
		if code, _ := curl("https://www.python.org"); code != "200" || server.count("www.python.org") != before {
			t.Error("curl must go past the VPN:", code, server.count("www.python.org")-before)
		}
		if got := own("https://www.python.org"); got != "200" || server.count("www.python.org") == before {
			t.Error("the others must use the VPN:", got)
		}
		save("vpnApps", []string{curlID})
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

	part("a proxy for programs", func(t *testing.T) {
		save("apps", []string{curlID})
		save("proxy", map[string]any{"on": true, "port": 11080, "password": "a long password"})
		again()
		for _, kind := range []string{"http", "socks5h"} {
			before := server.count("www.python.org")
			code, _ := curl("https://www.python.org", "-x", kind+"://127.0.0.1:11080", "-U", "vpnhub:a long password")
			if code != "200" || server.count("www.python.org") == before {
				t.Error("the proxy leads into the VPN, whoever uses it:", kind, code)
			}
			before = server.count("www.python.org")
			if code, _ := curl("https://www.python.org", "-x", kind+"://127.0.0.1:11080", "-U", "vpnhub:another one"); code == "200" || server.count("www.python.org") != before {
				t.Error("a wrong password:", kind, code)
			}
		}
		save("proxy", map[string]any{"on": false})
		save("apps", []string{})
		again()
		if code, _ := curl("https://www.python.org", "-x", "http://127.0.0.1:11080", "-U", "vpnhub:a long password"); code != "000" {
			t.Error("the proxy is still there:", code)
		}
	})

	part("guests at home", func(t *testing.T) {
		save("guests", map[string]any{"on": true, "port": 11090, "password": "kf7mx2pq9d"})
		w.ask("guard", nil)
		now := w.status().Core.Guests
		at := now.At
		if now.State != "open" || at == "" {
			t.Fatal("the computer does not find its home network while the VPN is on:", now)
		}
		if runtime.GOOS == "windows" && !firewallKnowsUs() {
			t.Error("the firewall stops the guests")
		}
		for _, one := range []struct {
			door, password string
			in             bool
		}{{at, "kf7mx2pq9d", true}, {at, "another one", false}, {"127.0.0.1", "kf7mx2pq9d", false}} {
			before := server.count("www.python.org")
			code, _ := curl("https://www.python.org", "-x", "http://"+one.door+":11090", "-U", "vpnhub:"+one.password)
			if in := code == "200" && server.count("www.python.org") > before; in != one.in || !in && code == "200" {
				t.Error("the door for guests:", one, code)
			}
		}
		save("guests", map[string]any{"on": false})
		w.ask("guard", nil)
		if call, err := net.DialTimeout("tcp4", at+":11090", 3*time.Second); err == nil {
			_ = call.Close()
			t.Error("the door is still open")
		}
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

	part("Russian sites", func(t *testing.T) {
		save("lists", []string{"banks", "gov", "ru"})
		defer func() { save("lists", []string{}); again() }()
		again()
		for site, through := range map[string]bool{
			"https://ya.ru/robots.txt": false, "https://yastatic.net/robots.txt": false, // the second one is not in a Russian zone
			"https://4pda.ru/":     true, // closed in Russia
			"https://example.com/": true,
		} {
			host := strings.Split(site, "/")[2]
			before := server.count(host)
			code, _ := patiently(t, func() (string, string) { return curl(site) })
			if used := server.count(host) > before; used != through || (code != "200" && host != "4pda.ru") {
				t.Errorf("%s: %s, through the VPN: %v", host, code, used)
			}
		}
	})

	part("ads and fraud", func(t *testing.T) { adsAndFraud(t, w, server, hub, save, again) })

	part("a pause in the window", func(t *testing.T) {
		startWindow(t)
		shot(t, "7-pause", pauseButton)
		shot(t, "7-paused", shortPause)
		if got := w.status(); got.State != "off" || time.Until(time.UnixMilli(got.Pause)).Round(time.Minute) != 15*time.Minute {
			t.Errorf("no pause: %+v", got)
		}
		if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
			t.Error("the internet does not go past the VPN:", code, ip)
		}
		w.ask("start", nil)
		w.until("on again", working)
		time.Sleep(2 * time.Second) // the window looks every second
		shot(t, "7-own", pauseButton, ownPause)
		shot(t, "7-own-paused", ownPause)
		if got := w.status(); got.State != "off" || time.Until(time.UnixMilli(got.Pause)).Round(time.Minute) != 30*time.Minute {
			t.Errorf("no pause of an own length: %+v", got)
		}
		killProgram(t)
		w.ask("pause", 5) // another end for the same pause
		w.until("on by itself, without the window", working)
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
			t.Error("past the VPN:", code, ip)
		}
		startWindow(t)
	})

	part("the terminal", func(t *testing.T) { inTheTerminal(t, w, server, hub, save) })

	part("a WireGuard file of the person", func(t *testing.T) { ownFile(t, w, server) })

	part("without a hub", func(t *testing.T) { withoutHub(t, w, server, address, choices, save) })

	part("several ways at the same time", func(t *testing.T) { ownWays(t, w, server, address, hub, choices, save, again) })

	// the protocols that the servers of people really have, each with a site, 64 KB and UDP
	part("other protocols", func(t *testing.T) {
		connections := server.openOthers(t)
		hub.more.Store(secondServer(t, connections))
		w.ask("refresh", "hub-trial")
		hubs := choices["hubs"].([]any)
		save("mtu", 1100) // without the tuning they are tried in TestServersOfTheTrial
		save("browser", "firefox")
		save("up", 50)
		save("down", 100)
		defer func() { // the next parts need the first server, also when this one fails
			hub.more.Store("")
			for name, usual := range map[string]any{"mtu": 0, "browser": "", "up": 0, "down": 0} {
				save(name, usual)
			}
			save("hubs", hubs)
			w.ask("refresh", "hub-trial")
			again()
		}()
		for proto := range connections {
			mine := maps.Clone(hubs[0].(map[string]any))
			mine["server"], mine["protocols"] = "s2", map[string]string{"s2": proto}
			save("hubs", []any{mine})
			again()
			before := server.countAll()
			if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.countAll() == before {
				t.Errorf("%s: %s %s, %d connections", proto, code, ip, server.countAll()-before)
			}
			t.Logf("%s: %s", proto, w.ask("probe", map[string]string{"hub": "hub-trial", "name": "s2/" + proto}))
			before = server.count("udp " + timeServer)
			if answered := clock(); !answered || server.count("udp "+timeServer) == before {
				t.Errorf("%s: UDP answered: %v, %d packets", proto, answered, server.count("udp "+timeServer)-before)
			}
			if chain := w.status().Core.Chain; !slices.Contains(chain, "s2/"+proto) {
				t.Error(proto, chain)
			}

			if proto == "awg" { // the first server has an address that means nothing inside a tunnel
				continue
			}
			mine["server"], mine["through"] = "s1", "s2"
			save("hubs", []any{mine})
			again()
			before = server.count("127.0.0.1")
			if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("127.0.0.1") == before {
				t.Errorf("through %s: %s %s, %d connections", proto, code, ip, server.count("127.0.0.1")-before)
			}
			if core := w.status().Core; !slices.Contains(core.Chain, "s1/outline") || core.Entry != "s2/"+proto {
				t.Errorf("through %s: %+v", proto, core)
			}
		}
	})

	// 9.9.9.9 is not used by anything else here, so every answer must have come through the server
	part("nothing leaks while it connects again", func(t *testing.T) {
		before, answers, end := server.count("9.9.9.9"), 0, time.Now().Add(9*time.Second)
		for i := 0; time.Now().Before(end); i++ {
			if i%8 == 0 {
				w.ask("restart", nil)
			}
			if reaches("9.9.9.9:443") {
				answers++
			}
		}
		through := server.count("9.9.9.9") - before
		t.Logf("%d answers, %d connections through the server", answers, through)
		if answers == 0 || through < answers {
			t.Errorf("%d of %d went past the VPN", answers-through, answers)
		}
		w.until("on", working)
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

	part("the server moves to another address", func(t *testing.T) {
		next := &vpnServer{card: card}
		serverMoves(t, hub, next, server.close, func() string { code, _ := curl("https://example.com"); return code })
		w.until("on", working)
		w.ask("refresh", "hub-trial")
		if said := saidAbout(t, hub); said["s1"]["outline"][0] == 0 {
			t.Error("the hub does not hear that the server answers:", said)
		}
		save("reports", false)
		w.ask("refresh", "hub-trial")
		if said := saidAbout(t, hub); said != nil {
			t.Error("the person has forbidden it:", said)
		}
		save("reports", true)
		_, err := server.open(address)
		must(t, err)
		hub.port.Store("")
		w.ask("refresh", "hub-trial")
		time.Sleep(3 * time.Second)
		next.close()
		w.until("on again", working)
	})

	part("a request for help", func(t *testing.T) { asksForHelp(t, w, server, address, hub, choices, save, again) })

	part("the network goes away and comes back", func(t *testing.T) {
		loseNetwork(t, card)
		started := time.Now()
		for { // the address of the network card comes back in a few seconds
			if code, ip := curl("https://example.com"); code == "200" && strings.HasPrefix(ip, "198.18.") {
				t.Logf("the internet is back after %.1f s", time.Since(started).Seconds())
				t.Log("the service: ", serviceLog())
				break
			}
			if time.Since(started) > 60*time.Second {
				t.Fatalf("no internet: %+v\n%s", w.status(), network()+serviceLog()+string(w.ask("journal", nil)))
			}
			time.Sleep(time.Second)
		}
		w.until("on again", working)
	})

	part("the DNS server of the VPN is lost", func(t *testing.T) {
		const noticed = "DNS server of the VPN was lost"
		before := strings.Count(serviceLog(), noticed)
		if before > 0 {
			t.Log("it was lost by itself before:", serviceLog())
		}
		if !loseDNS(t) {
			t.Skip("the core does not depend on it here")
		}
		patience := 45 * time.Second
		if runtime.GOOS == "linux" { // the service hears about it there
			patience = 5 * time.Second
		} else if _, ip := curl("https://example.com"); strings.HasPrefix(ip, "198.18.") {
			t.Error("it is not lost:", ip)
		}
		for started := time.Now(); ; time.Sleep(time.Second) {
			if code, ip := curl("https://example.com"); code == "200" && strings.HasPrefix(ip, "198.18.") && strings.Count(serviceLog(), noticed) > before {
				t.Logf("the DNS server is back after %.1f s", time.Since(started).Seconds())
				return
			}
			if time.Since(started) > patience {
				t.Fatal("no DNS server of the VPN:", network(), serviceLog())
			}
		}
	})

	part("a crash of the service", func(t *testing.T) {
		killService(t)
		time.Sleep(time.Second)
		w.until("on again", working)
		// from memory it makes the service die or hang now and then, see third_party/sing-tun
		if runtime.GOOS == "windows" && !strings.Contains(output("tasklist", "/m", "wintun.dll"), "vpnhub-service.exe") {
			t.Error("the library of the driver is not loaded from its file")
		}
		// a question to DNS that was on its way in that second is lost, and Windows waits before it asks again
		for started := time.Now(); ; {
			code, ip := curl("https://example.com")
			if code == "200" && strings.HasPrefix(ip, "198.18.") {
				t.Logf("a site opens after %.1f s", time.Since(started).Seconds())
				break
			}
			if ip != "" || time.Since(started) > 20*time.Second {
				t.Fatal(code, ip, network(), serviceLog())
			}
		}
	})

	part("the interface of the service before is still there", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("it disturbs only on a Mac")
		}
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		goes := leaveCard(t)
		w.ask("start", nil)
		time.Sleep(7 * time.Second)
		if got := w.status(); got.State != "connecting" {
			t.Errorf("it must wait: %+v", got)
		}
		goes()
		w.until("on", working)
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
			t.Error(code, ip, network(), serviceLog())
		}
	})

	part("another network has the address of the VPN", func(t *testing.T) {
		address := func() string { // of new connections, nothing is sent
			conn, err := net.Dial("udp4", "1.1.1.1:443")
			must(t, err)
			defer conn.Close()
			return conn.LocalAddr().(*net.UDPAddr).IP.String()
		}
		after := func(change func()) string {
			t.Helper()
			w.ask("stop", nil)
			w.until("off", func(s status) bool { return s.State == "off" })
			change()
			w.ask("start", nil)
			w.until("on", working)
			if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
				t.Error(code, ip, network(), serviceLog())
			}
			return address()
		}
		const usual, second = "172.19.0.1", "10.219.0.1"
		if got := address(); got == second {
			t.Skip("another network of this machine has it already")
		} else if got != usual {
			t.Fatal(got, network())
		}
		free := func() {}
		defer func() { free() }()
		if got := after(func() { free = takeAddress(t) }); got != second {
			t.Error("the address is taken:", got, network())
		}
		if got := after(free); got != usual {
			t.Error("the address is free again:", got, network())
		}
	})

	part("an update with the VPN on", func(t *testing.T) {
		setup(t)
		*w = *openWindow(whole) // the setup has closed the helper together with the window
		w.t = t
		w.until("on again", working)
		startWindow(t)
		shot(t, "4-after-update")
		shot(t, "4-direct", direct)
		killProgram(t)
		startWindow(t)
		shot(t, "4-settings", settings)
		shot(t, "4-settings-end", "wheel:-3000")
	})

	part("an update while another program reads the files", func(t *testing.T) {
		if !updateWhileFilesAreRead(t) {
			t.Skip("it disturbs only on Windows")
		}
		*w = *openWindow(whole)
	})

	part("an update by itself", func(t *testing.T) {
		defer func() { *w = *openWindow(whole) }() // the service was another one
		updateByItself(t)
	})
	w.until("on after the update", working)

	part("a person without the rights of an administrator", func(t *testing.T) {
		out := asOrdinaryPerson(t)
		if !strings.Contains(out, `"version"`) || !strings.Contains(out, "STORE CLOSED") || !strings.Contains(out, `"state":"on"`) {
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
		t.Logf("network: %s", network())
		t.Logf("log of the service:\n%s", serviceLog())
	}

	// Windows crashed as a whole when the interface went away under the packets of other programs
	part("switching while other programs load", func(t *testing.T) {
		stop := loadAllTheTime()
		defer stop()
		for range 25 {
			w.ask("start", nil)
			w.until("on", working)
			// "on" is a promise: the very first site goes through the VPN
			if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
				t.Error("on, but past the VPN:", code, ip, network(), serviceLog())
			}
			w.ask("stop", nil)
			w.until("off", func(s status) bool { return s.State == "off" && s.Error == "" })
		}
	})

	part("removal with the VPN on", func(t *testing.T) {
		w.ask("start", nil)
		w.until("on", working)
		startWindow(t)
		remove(t)
		for _, path := range everything {
			if _, err := os.Lstat(path); err == nil {
				t.Error("left behind:", path)
			}
		}
		if serviceExists() {
			t.Error("the service is left behind")
		}
		if inPath(t) {
			t.Error("the command is left behind")
		}
		if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
			t.Error("the internet is not back:", code, ip)
		}
	})

	// what people have now: its settings must stay good for the new version
	part("an update of the published version", func(t *testing.T) {
		fresh, published := os.Getenv("SETUP"), os.Getenv("PUBLISHED")
		if published == "" {
			t.Skip("no PUBLISHED")
		}
		t.Setenv("SETUP", published)
		setup(t)
		*w = *openWindow(whole)
		w.t = t
		t.Logf("before: %s", w.ask("device", nil))
		save("active", "hub-trial")
		w.ask("refresh", "hub-trial")
		w.ask("start", nil)
		w.until("on", working)
		t.Setenv("SETUP", fresh)
		setup(t)
		*w = *openWindow(whole)
		w.t = t
		t.Logf("after: %s", w.ask("device", nil))
		w.until("on again", working)
		before := server.count("example.com")
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
			seen, state := server.count("example.com")-before, network()
			code2, ip2 := curl("https://example.com")
			t.Error(code, ip, "through the VPN:", seen, "again:", code2, ip2, serviceLog(), state)
		}
		terminal(t, 0)
		startWindow(t)
		shot(t, "9-after-the-published")
		remove(t)
	})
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
