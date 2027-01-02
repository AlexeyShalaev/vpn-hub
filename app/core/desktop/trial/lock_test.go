//go:build trial && !phone

package trial

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	D "github.com/miekg/dns"
)

const (
	nobody6 = "2001:db8:9::9"
	strange = "203.0.113.77" // not an address of the VPN
)

// traces of what must not be seen on the network card. An answer to something older may still come.
var traces = map[string]string{"IPv4": "> " + nobody, "IPv6": "> " + nobody6, "DNS": "> 8.8.8.8", "names": secret}

// knock is what programs do that know nothing about the VPN.
func knock() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var all sync.WaitGroup
	again := func(pause time.Duration, do func(ctx context.Context, i int)) {
		all.Go(func() {
			for i := 0; ctx.Err() == nil; i++ {
				one, end := context.WithTimeout(ctx, time.Second)
				do(one, i)
				end()
				time.Sleep(pause)
			}
		})
	}
	send := func(ctx context.Context, network, address, text string) {
		// macOS may let a write of an IPv6 packet return nonsense, and Go panics: https://github.com/golang/go/issues/75216
		defer func() { _ = recover() }()
		if conn, err := new(net.Dialer).DialContext(ctx, network, address); err == nil {
			_, _ = conn.Write([]byte(text))
			conn.Close()
		}
	}
	question, _ := new(D.Msg).SetQuestion("example.net.", D.TypeA).Pack()
	again(50*time.Millisecond, func(ctx context.Context, _ int) { send(ctx, "tcp4", nobody+":443", "hello") })
	again(50*time.Millisecond, func(ctx context.Context, _ int) { send(ctx, "udp4", nobody+":9999", "hello") })
	again(50*time.Millisecond, func(ctx context.Context, _ int) { send(ctx, "udp6", "["+nobody6+"]:9999", "hello") })
	again(50*time.Millisecond, func(ctx context.Context, _ int) { send(ctx, "udp4", "8.8.8.8:53", string(question)) })
	again(200*time.Millisecond, func(ctx context.Context, i int) {
		_, _ = net.DefaultResolver.LookupIPAddr(ctx, fmt.Sprintf("%s%d-%d.example.net", secret, os.Getpid(), time.Now().UnixNano()))
	})
	return func() { cancel(); all.Wait() }
}

// openVPN gives the VPN server a way out that the app takes for another VPN.
func openVPN(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "openvpn")
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	run(t, "go", "build", "-tags", "trial", "-o", file, "./relay")
	relay := exec.Command(file)
	relay.Stderr = os.Stderr
	out, err := relay.StdoutPipe()
	must(t, err)
	must(t, relay.Start())
	t.Cleanup(func() { _ = relay.Process.Kill(); _ = relay.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	must(t, err)
	return strings.TrimSpace(address)
}

// TestNoInternetWithoutTheVPN looks at the network card like the provider does. It ends with a fresh installation.
func TestNoInternetWithoutTheVPN(t *testing.T) {
	card, err := net.InterfaceByIndex(defaultCard(t))
	must(t, err)
	server := &vpnServer{exit: openVPN(t)}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub := openHub(t, "127.0.0.1", port)
	other := openCompany(t, server)
	router := routerOf(t, card)
	addIPv6(t, card)
	w := openWindow(t)
	defer func() { // whatever happens, this computer must have the internet
		companyOff(t)
		t.Log("open: ", output(asAdministrator[0], append(asAdministrator[1:], "open")...))
		if t.Failed() {
			t.Log(serviceLog(), network())
		}
	}()

	choices := map[string]any{
		"hubs":   []any{map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
		"active": "hub-trial", "lan": true, "language": "ru", "lock": true, "autoStart": false,
	}
	save := func(name string, value any) {
		t.Helper()
		choices[name] = value
		text, _ := json.Marshal(choices)
		w.ask("save", string(text))
	}
	off := func(s status) bool { return s.State == "off" && s.Error == "" && s.Lock == "" }
	closed := func(s status) bool { return working(s) && s.Lock == "closed" }
	// One run of the service opens it through the VPN once: the way out of the server passes for another VPN, so the
	// service gives the real address of the site from then on, see gateways, and the way out refuses that.
	page := "example.com"
	site := func(t *testing.T, want string) { // "ours", "past" or "closed"
		t.Helper()
		got := ""
		for started := time.Now(); time.Since(started) < 20*time.Second; time.Sleep(time.Second) {
			code, ip := curl("https://"+page, "-I")
			switch {
			case code == "000":
				got = "closed"
			case strings.HasPrefix(ip, "198.18."):
				got = "ours"
			default:
				got = "past"
			}
			if got == want {
				return
			}
			if want == "closed" {
				break // once is enough
			}
		}
		t.Errorf("a site is %s instead of %s", got, want)
	}
	past := func(t *testing.T, address, host string) {
		t.Helper()
		before := server.count(host)
		code, _ := patiently(t, func() (string, string) { return curl(address, "-I") })
		if code != "200" || server.count(host) != before {
			t.Errorf("%s must go past the VPN: %s", host, code)
		}
	}
	step := func(what string, do func(t *testing.T)) {
		t.Run(what, func(sub *testing.T) {
			w.t = sub
			defer func() { w.t = t }()
			do(sub)
		})
	}
	// quiet looks at the network card all the time that the steps take. It gives what was seen there.
	quiet := func(steps func()) string {
		t.Helper()
		look, started := watchCard(t, card), time.Now()
		steps()
		time.Sleep(max(time.Second, 16*time.Second-time.Since(started))) // the other VPN calls its server every five seconds, if it is on time
		seen := look()
		if !strings.Contains(seen, farServer) {
			t.Error("the network card was not watched, or the other VPN does not reach its server")
		}
		for name, trace := range traces {
			if count := strings.Count(seen, trace); count > 0 {
				at := strings.Index(seen, trace)
				t.Errorf("%s went past the VPN %d times: …%s…", name, count, seen[max(0, at-300):min(len(seen), at+300)])
			}
		}
		return seen
	}

	real, err := net.LookupHost("example.com") // a program may keep the address from before the VPN
	must(t, err)
	byAddress := func(t *testing.T, open bool) {
		t.Helper()
		for _, ip := range real {
			if strings.Contains(ip, ":") {
				continue
			}
			if code, _ := curl("https://example.com", "-I", "--resolve", "example.com:443:"+ip); !open && code != "000" {
				t.Error("the site is open by its real address:", ip, code)
			}
		}
	}

	knockLikeApple(t)
	stop := knock()
	defer stop()
	look := watchCard(t, card)
	time.Sleep(5 * time.Second)
	seen := look()
	for name, trace := range traces {
		t.Logf("%s without the VPN: seen %d times", name, strings.Count(seen, trace))
		if !strings.Contains(seen, trace) {
			t.Fatalf("this trial proves nothing, it does not see %s:\n%s", name, seen[:min(len(seen), 3000)])
		}
	}

	save("lock", true)
	w.ask("refresh", "hub-trial")
	site(t, "past") // the setting alone closes nothing
	companyOn(t, other, companyNetwork, companyZone)

	w.ask("start", nil)
	w.until("on", closed)
	time.Sleep(time.Second) // macOS needs a moment to take such programs away from their own way, see knock.swift
	quiet(func() {
		step("connecting again", func(t *testing.T) {
			site(t, "ours")
			for range 3 {
				w.ask("restart", nil)
				time.Sleep(2 * time.Second)
			}
			w.until("on again", closed)
		})
		step("sites and programs past the VPN", func(t *testing.T) {
			save("sites", []string{"python.org"})
			w.ask("restart", nil)
			time.Sleep(3 * time.Second)
			w.until("on again", closed)
			past(t, "https://www.python.org", "www.python.org")
			save("sites", []string{})
			save("apps", []string{curlID})
			w.ask("restart", nil)
			time.Sleep(3 * time.Second)
			w.until("on again", closed)
			past(t, "https://example.com", "example.com")
			save("apps", []string{})
			w.ask("restart", nil)
			time.Sleep(3 * time.Second)
			w.until("on again", closed)
		})
		step("the server is silent", func(t *testing.T) {
			server.close()
			site(t, "closed")
			_, err := server.open(address)
			must(t, err)
			w.until("on again", closed)
		})
		step("a crash of the service", func(t *testing.T) {
			for range 8 { // what has started inside the VPN must not go on past it, and that is a matter of milliseconds
				defer knock()()
			}
			for range 3 { // after one more the service leaves the VPN off for a while, see crashes
				killService(t)
				time.Sleep(time.Second)
				w.until("on again", closed)
				time.Sleep(time.Second)
			}
			site(t, "ours")
			byAddress(t, true)
			time.Sleep(3 * time.Second) // the rules follow the other VPNs, see fitLock
		})
	})
	seen = quiet(func() {
		step("without the service", func(t *testing.T) {
			stopService(t)
			site(t, "closed")
			byAddress(t, false)
			if code, ip := curl("http://" + companySite); code != "200" {
				t.Error("the network of the other VPN is closed:", code, ip)
			}
			for range 5 {
				if conn, err := net.Dial("udp4", router+":9998"); err == nil {
					_, _ = conn.Write([]byte("home"))
					conn.Close()
				}
				time.Sleep(time.Second)
			}
			sendFromOurAddress(t, card, router+":9998")
		})
	})
	if !strings.Contains(seen, router+".9998") {
		t.Error("the home network is closed")
	}
	if runtime.GOOS == "windows" && (strings.Contains(seen, "172.19.0.1.") || !strings.Contains(seen, strange+".")) {
		t.Error("packets from the address of the VPN must not leave through the card, others must:", strings.Count(seen, "172.19.0.1."), strings.Count(seen, strange+"."))
	}
	closeAtStart(t)
	quiet(func() {
		step("the computer starts", func(t *testing.T) { site(t, "closed") })
		step("the service is back", func(t *testing.T) {
			startService(t)
			w.until("on again", closed)
			site(t, "ours")
		})
		step("an update", func(sub *testing.T) {
			setup(sub)
			*w = *openWindow(t) // the setup has closed the helper together with the window
			w.t = sub
			w.until("on again", closed)
			site(sub, "ours")
		})
	})

	step("the person turns the VPN off", func(t *testing.T) {
		w.ask("stop", nil)
		w.until("off", off)
		site(t, "past")
		w.ask("start", nil)
		w.until("on", closed)
	})
	pausing := func(t *testing.T, seconds int) (end time.Time) { // the end by a clock that nobody sets
		t.Helper()
		end = time.Now().Add(time.Duration(seconds) * time.Second)
		w.ask("pause", seconds)
		if s := w.status(); !off(s) || s.Pause == 0 {
			t.Errorf("no pause: %+v", s)
		}
		site(t, "past")
		return end
	}
	await := func(end time.Time) {
		t.Helper()
		if time.Until(end) < 0 {
			t.Error("the steps have taken longer than the pause")
		}
		time.Sleep(time.Until(end) + time.Second)
	}
	// afterPause looks at the network card from the second after the end of the pause on
	afterPause := func(how func()) {
		t.Helper()
		quiet(func() {
			how()
			w.until("on again", closed)
			step("after the pause", func(t *testing.T) { site(t, "ours") })
			if s := w.status(); s.Pause != 0 {
				t.Errorf("the pause is still there: %+v", s)
			}
		})
	}
	end := time.Time{}
	page = "example.org"
	step("a pause", func(t *testing.T) { end = pausing(t, 15) })
	await(end)
	afterPause(func() {})
	page = "example.com"
	step("a crash of the service in a pause", func(t *testing.T) {
		end = pausing(t, 25)
		killService(t)
		time.Sleep(2 * time.Second)
		w.until("still paused", func(s status) bool { return off(s) && s.Pause > 0 })
		site(t, "past")
	})
	await(end)
	afterPause(func() {})
	step("the service starts again in a pause", func(t *testing.T) {
		end = pausing(t, 40)
		stopService(t)
		site(t, "closed") // nobody would close it at the end
		startService(t)
		w.until("still paused", func(s status) bool { return off(s) && s.Pause > 0 })
		site(t, "past")
	})
	await(end)
	afterPause(func() {})
	step("the pause ends without the service", func(t *testing.T) {
		end = pausing(t, 15)
		stopService(t)
	})
	await(end)
	quiet(func() { step("still without it", func(t *testing.T) { site(t, "closed") }) })
	closeAtStart(t)
	afterPause(func() {
		step("the computer starts after the pause", func(t *testing.T) {
			site(t, "closed")
			startService(t)
		})
	})
	page = "example.org"
	step("somebody sets the clock back in a pause", func(t *testing.T) {
		end = pausing(t, 20)
		began := time.Now()
		setClock(t, began.Add(-2*time.Minute)) // more, and GitHub gives up on the machine
		t.Cleanup(func() { setClock(t, began.Add(time.Since(began))) })
		w.until("back in time", func(s status) bool { return s.State != "off" })
		if late := time.Since(end); late < -time.Second || late > 5*time.Second {
			t.Errorf("%s after the end", late)
		}
		w.until("on", closed)
		site(t, "ours")
	})
	page = "example.com"
	step("the person turns the setting off", func(t *testing.T) {
		save("lock", false)
		w.until("on and open", func(s status) bool { return working(s) && s.Lock == "" })
		stopService(t)
		site(t, "past")
		startService(t)
		save("lock", true)
		w.ask("start", nil)
		w.until("on", closed)
	})
	step("the way out without the service", func(t *testing.T) {
		stopService(t)
		site(t, "closed")
		t.Log(run(t, asAdministrator[0], append(asAdministrator[1:], "open")...))
		site(t, "past")
		startService(t)
		time.Sleep(3 * time.Second)
		if s := w.status(); !off(s) {
			t.Errorf("the VPN came back by itself: %+v", s)
		}
		site(t, "past")
		w.ask("start", nil)
		w.until("on", closed)
	})
	step("the way out with the service", func(t *testing.T) {
		run(t, asAdministrator[0], append(asAdministrator[1:], "open")...)
		w.until("off", off)
		site(t, "past")
		w.ask("start", nil)
		w.until("on", closed)
	})
	step("removal", func(t *testing.T) {
		companyOff(t)
		remove(t)
		site(t, "past")
		if left := rulesLeft(); left != "" {
			t.Error("left behind:", left)
		}
		setup(t)
		site(t, "past")
	})
}

// routerOf guesses: it has the first address of the network nearly everywhere.
func routerOf(t *testing.T, card *net.Interface) string {
	t.Helper()
	addresses, err := card.Addrs()
	must(t, err)
	for _, a := range addresses {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil {
			first := ip.IP.Mask(ip.Mask).To4()
			first[3]++
			return first.String()
		}
	}
	t.Fatal("no address")
	return ""
}
