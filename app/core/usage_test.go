package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// counts switches the counting on, with a file of its own.
func counts(t *testing.T) (home string) {
	t.Helper()
	home, atHome := t.TempDir(), staysHome
	staysHome = func(ip netip.Addr) bool { return ip.Is4() && ip.As4()[0] == 10 }
	CountUsage(home, `{"usage": true}`)
	t.Cleanup(func() { CountUsage(home, `{}`); staysHome = atHome })
	return home
}

type usedItem struct {
	ID, Kind, Name string
	VPN, Direct    int64
}

func usedNow(t *testing.T, home string, days int) map[string]usedItem {
	t.Helper()
	var out struct {
		From  string
		Items []usedItem
	}
	if err := json.Unmarshal([]byte(Usage(home, days)), &out); err != nil {
		t.Fatal(err)
	}
	list := map[string]usedItem{}
	for _, one := range out.Items {
		list[one.Kind+" "+one.ID] = one
	}
	return list
}

func inFile(home string) string {
	text, _ := os.ReadFile(filepath.Join(home, usageFile))
	return string(text)
}

// past is the core at work where everything goes past the VPN, to servers of this computer.
func past(t *testing.T) ran {
	t.Helper()
	cfg, err := prepare(t.TempDir(), twoServers, `{"onlySites": true}`)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Proxies[groupTop] = newEntrance(cfg.Proxies[groupTop])
	countWays(cfg.Proxies)
	executor.ApplyConfig(cfg, true)
	t.Cleanup(func() { closeConnections(); executor.Shutdown(); closeProxies(forgetProxies()) })
	return ran{t: t}
}

// echoes gives back everything over TCP and UDP and counts it.
func echoes(t *testing.T) (tcp, udp netip.AddrPort, all *atomic.Int64) {
	t.Helper()
	all = &atomic.Int64{}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	packets, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close(); packets.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				n, _ := io.Copy(conn, conn)
				all.Add(2 * n)
			}()
		}
	}()
	go func() {
		for data := make([]byte, 2048); ; {
			n, from, err := packets.ReadFrom(data)
			if err != nil {
				return
			}
			all.Add(int64(2 * n))
			_, _ = packets.WriteTo(data[:n], from)
		}
	}()
	return netip.MustParseAddrPort(listener.Addr().String()), netip.MustParseAddrPort(packets.LocalAddr().String()), all
}

func program(network C.NetWork, to netip.AddrPort, host, file string) *C.Metadata {
	return &C.Metadata{
		NetWork: network, Type: C.TUN, SrcIP: netip.MustParseAddr(TunAddress()), SrcPort: uint16(nextPort()),
		DstIP: to.Addr(), DstPort: to.Port(), SniffHost: host, Process: file[strings.LastIndex(file, "/")+1:], ProcessPath: file,
	}
}

// says sends something over TCP and waits for all of it to come back.
func says(t *testing.T, what *C.Metadata, size int) (end func()) {
	t.Helper()
	near, far := net.Pipe()
	done := make(chan bool)
	go func() { tunnel.Tunnel.HandleTCPConn(far, what); close(done) }()
	go func() { _, _ = near.Write(make([]byte, size)) }()
	_ = near.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(near, make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	return func() { near.Close(); <-done }
}

type packet struct {
	latePacket
	data []byte
	back chan int
}

func (p packet) Data() []byte                                { return p.data }
func (p packet) WriteBack(b []byte, _ net.Addr) (int, error) { p.back <- len(b); return len(b), nil }

func TestShortConnectionsPastTheVPNAreCounted(t *testing.T) {
	home := counts(t)
	past(t)
	tcp, udp, all := echoes(t)
	started := time.Now()
	says(t, program(C.TCP, tcp, "rr3.googlevideo.com", ""), 30_000)()
	says(t, program(C.TCP, tcp, "WWW.YouTube.com.", ""), 20_000)()
	says(t, program(C.TCP, tcp, "img.cdn.shop.example.co.uk", ""), 700)()
	says(t, program(C.TCP, tcp, "", "/Applications/Some Game.app/Contents/MacOS/game"), 50)()
	says(t, program(C.TCP, tcp, "", ""), 5)()
	if took := time.Since(started); took > time.Second {
		t.Log("a slow computer:", took)
	}

	// QUIC: a packet with the name inside
	quic := packet{latePacket{&net.UDPAddr{IP: net.IPv4(172, 19, 0, 1), Port: nextPort()}}, make([]byte, 1200), make(chan int, 1)}
	tunnel.Tunnel.HandleUDPPacket(quic, program(C.UDP, udp, "i.ytimg.com", ""))
	select {
	case <-quic.back:
	case <-time.After(5 * time.Second):
		t.Fatal("no answer over UDP")
	}
	quicly := int64(2 * 1200)
	eventually(t, "not counted while it is open", 5*time.Second, func() bool {
		got := usedNow(t, home, 1)["video youtube"]
		return got.Direct == 100_000+quicly && got.VPN == 0 && got.Name == "YouTube"
	})
	closeConnections()
	got := usedNow(t, home, 1)
	for what, want := range map[string]int64{
		"video youtube": 100_000 + quicly, "site example.co.uk": 1400, "program Some Game": 100, "noname ": 10,
	} {
		if got[what].Direct != want || got[what].VPN != 0 {
			t.Error(what, got[what], want)
		}
	}
	eventually(t, "not what the servers have seen", 5*time.Second, func() bool { return all.Load() == 100_000+quicly+1400+100+10 })
	up, down := statistic.DefaultManager.Total()
	if len(got) != 4 || up+down < all.Load() {
		t.Error(got, up, down)
	}
	if len(tracked(&usage.past, func(statistic.Tracker) bool { return true })) > 0 || len(usage.open) > 0 {
		t.Error("remembered after the end")
	}
}

func TestLongConnectionsAreCountedOnce(t *testing.T) {
	home := counts(t)
	past(t)
	tcp, _, _ := echoes(t)
	near, far := net.Pipe()
	done := make(chan bool)
	go func() { tunnel.Tunnel.HandleTCPConn(far, program(C.TCP, tcp, "www.youtube.com", "")); close(done) }()
	say := func(size int) {
		go func() { _, _ = near.Write(make([]byte, size)) }()
		if _, err := io.ReadFull(near, make([]byte, size)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		say(1000)
		want := int64(2000 * (i + 1))
		eventually(t, "not counted while it is open", 5*time.Second, func() bool { // the core adds what it has sent a moment later
			usage.save()
			usage.save()
			return strings.Contains(inFile(home), fmt.Sprint(want)) && usedNow(t, home, 1)["video youtube"].Direct == want
		})
	}
	say(1000)
	near.Close()
	<-done
	usage.save()
	if got := usedNow(t, home, 1)["video youtube"].Direct; got != 8000 {
		t.Error(got)
	}
}

// What the core itself has counted is what all services have together, whatever way they go.
func TestEveryWayIsCountedOnce(t *testing.T) {
	for _, through := range []string{"", "s3"} {
		t.Run("through "+through, func(t *testing.T) {
			home := counts(t)
			w := newWorld(t, laneRests, map[string]any{
				"server": "s1", "through": through,
				"ways": []Way{{Set: "youtube", Server: "s2"}, {Sites: []string{"wiki.example"}, Server: "own-whole"}},
			}, "s1", []string{"xray"}, "s2", []string{"xray"}, "s3", []string{"xray_xhttp"}, "own", []string{"awg"})
			statistic.DefaultManager.ResetStatistic()
			hosts := map[string]string{"www.youtube.com": "video youtube", "deep.wiki.example": "site wiki.example", "a.other.example": "site other.example"}
			visit := func() {
				for host := range hosts {
					if got := w.open(host + ":" + w.port); got != "page of "+host {
						t.Fatal(host, got)
					}
				}
			}
			same := func() {
				t.Helper()
				eventually(t, "counted wrong", 5*time.Second, func() bool {
					sum := int64(0)
					for _, one := range usedNow(t, home, 1) {
						sum += one.VPN
						if one.Direct != 0 {
							t.Fatal("past the VPN:", one)
						}
					}
					up, down := statistic.DefaultManager.Total()
					return sum == up+down && sum > 0
				})
			}
			visit()
			same()
			got := usedNow(t, home, 1)
			for host, what := range hosts {
				if got[what].VPN < 100 {
					t.Error(host, "is not there:", got)
				}
			}
			if len(got) != 3 {
				t.Error("something else is there:", got)
			}
			if through != "" {
				return
			}
			w.lanes["s2"].lend() // the sites of a silent server go the usual way
			visit()
			same()
			if again := usedNow(t, home, 1)["video youtube"].VPN; again != 2*got["video youtube"].VPN {
				t.Error("the usual way:", again, got["video youtube"].VPN)
			}
		})
	}
}

func TestTheAppItselfIsNotCounted(t *testing.T) {
	home := counts(t)
	past(t)
	tcp, _, _ := echoes(t)
	client := through(tunnel.Proxies()["DIRECT"].DialContext)
	client.Timeout = 300 * time.Millisecond
	_, _ = client.Get("http://" + tcp.String())
	what := program(C.TCP, tcp, "www.gstatic.com", "")
	what.Type = C.INNER
	conn, err := tunnel.Proxies()["DIRECT"].DialContext(t.Context(), what)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("check"))
	conn.Close()
	if got := usedNow(t, home, 1); len(got) > 0 || len(usage.open) > 0 {
		t.Error(got)
	}
}

func TestWithoutPermissionNothingIsKept(t *testing.T) {
	home := counts(t)
	past(t)
	tcp, _, _ := echoes(t)
	says(t, program(C.TCP, tcp, "www.youtube.com", ""), 1000)()
	end := says(t, program(C.TCP, tcp, "www.youtube.com", ""), 1000)
	usage.save()
	file := filepath.Join(home, usageFile)
	if about, err := os.Stat(file); err != nil || about.Mode().Perm() != 0o600 && runtime.GOOS != "windows" {
		t.Fatal(about, err)
	}
	CountUsage(home, `{"usage": false}`)
	nothing := func(when string) {
		t.Helper()
		if left, _ := filepath.Glob(filepath.Join(home, "*")); len(left) > 0 {
			t.Error(when, left)
		}
		if got := Usage(home, 30); got != `{"from":"","items":[]}` {
			t.Error(when, got)
		}
	}
	nothing("switched off:")
	end()
	says(t, program(C.TCP, tcp, "www.youtube.com", ""), 1000)()
	usage.save()
	nothing("after the last connection:")
	CountUsage(home, `{"usage": true}`)
	nothing("switched on again:")
	runs(home, `{}`, `{}`) // a start of the VPN with settings that do not say yes
	if usage.on.Load() {
		t.Error("counts without permission")
	}
}

func TestForgetUsage(t *testing.T) {
	home := counts(t)
	past(t)
	tcp, _, _ := echoes(t)
	end := says(t, program(C.TCP, tcp, "www.youtube.com", ""), 1000)
	eventually(t, "not counted", 5*time.Second, func() bool { return usedNow(t, home, 1)["video youtube"].Direct == 2000 })
	usage.save()
	passed.keep(home, "place", "example.com", passedOne{Result: pastOpens, At: clock()})
	ForgetUsage(home)
	if left, _ := filepath.Glob(filepath.Join(home, "*")); len(left) > 0 || len(usedNow(t, home, 30)) > 0 {
		t.Error(left, Usage(home, 30))
	}
	end()
	says(t, program(C.TCP, tcp, "www.twitch.tv", ""), 100)()
	if got := usedNow(t, home, 1); len(got) != 1 || got["video twitch"].Direct != 200 {
		t.Error("it does not go on:", got)
	}
	other := t.TempDir() // the app of an iPhone while the VPN is off
	_ = os.WriteFile(filepath.Join(other, usageFile), []byte(`{"`+dayBefore(0)+`": {"steam": {"vpn": 7}, "gone": null}}`), 0o600)
	if got := usedNow(t, other, 1); len(got) != 1 || got["games steam"].VPN != 7 {
		t.Error(got)
	}
	ForgetUsage(other)
	if inFile(other) != "" {
		t.Error("the file is there")
	}
}

func TestWhatIsWrittenDown(t *testing.T) {
	for host, want := range map[string]string{
		"a.b.c.example.com": "example.com", "secret.shop.example.co.uk": "example.co.uk", "A.Example.COM.": "example.com", "xn--80a.xn--p1ai": "xn--80a.xn--p1ai",
		"https://user:pass@secret.example.org:8443/path?q=1": "example.org", "secret.example.org/path": "example.org", "secret.example.org:443": "example.org",
		"secret。deep。example。org": "example.org", "secret..example.org": "-", "co.uk": "co.uk", "printer": "-", "secret example": "-", "../../etc": "-", "10.0.0.1:80": "-",
		"youtube": "-", "*": "-", "app:x": "-", strings.Repeat("a", 200) + ".com": "-", "secret.vercel.app": "secret.vercel.app", "me.github.io": "github",
	} {
		if got := usedBy(&C.Metadata{Host: host}); got != want {
			t.Errorf("%s: %q, not %q", host, got, want)
		}
	}
	for file, want := range map[string]string{
		"/Users/someone/Applications/Telegram.app/Contents/Frameworks/Helper.app/Contents/MacOS/Helper": "app:Telegram",
		`C:\Users\someone\AppData\Roaming\Zoom\Zoom.exe`:                                                "app:Zoom.exe", "/usr/bin/curl": "app:curl", "org.example.app": "app:org.example.app", "": "-",
	} {
		if got := usedBy(&C.Metadata{DstIP: netip.MustParseAddr("203.0.113.7"), ProcessPath: file}); got != want {
			t.Errorf("%s: %q", file, got)
		}
	}
	if got := usedBy(&C.Metadata{DstIP: netip.MustParseAddr("149.154.167.51"), Process: "x"}); got != "telegram" {
		t.Error(got)
	}

	home := counts(t)
	past(t)
	tcp, _, _ := echoes(t)
	for _, host := range []string{"secret.deep.example.com", "secret.example.org", "secret.googlevideo.com", "secret.example.net/path"} {
		says(t, program(C.TCP, tcp, host, "/Users/someone/bin/tool"), 100)()
	}
	says(t, program(C.TCP, tcp, "", "/Users/someone/bin/tool"), 100)()
	usage.save()
	text := inFile(home)
	for _, never := range []string{"secret", "deep", "googlevideo", "path", "someone", "/", "127.0.0.1", ":" + fmt.Sprint(tcp.Port())} {
		if text == "" || strings.Contains(text, never) {
			t.Error(never, "is in the file:", text)
		}
	}
	if clocks := regexp.MustCompile(`\d\d:\d\d|T\d\d`); clocks.MatchString(text) {
		t.Error("a time is in the file:", text)
	}
}

func TestHomeIsNotCounted(t *testing.T) {
	for address, want := range map[string]bool{"192.168.1.5": true, "10.66.0.5": true, "127.0.0.1": true, "8.8.8.8": false, "198.18.0.5": false} {
		if staysHome(netip.MustParseAddr(address)) != want {
			t.Error(address)
		}
	}
	if staysHome(netip.Addr{}) {
		t.Error("a name without an address")
	}
	home := counts(t)
	conn := func(target *C.Metadata) {
		near, far := net.Pipe()
		defer far.Close()
		_ = usage.conn(statistic.NewTCPTracker(outbound.NewConn(near, outbound.NewReject()), &usage.past, target, nil, 50, 0, false), true).Close()
	}
	conn(&C.Metadata{Host: "nas.example", DstIP: netip.MustParseAddr("10.0.0.7")})
	conn(&C.Metadata{Host: "far.example", DstIP: netip.MustParseAddr("203.0.113.7")})
	if got := usedNow(t, home, 1); len(got) != 1 || got["site far.example"].Direct != 50 {
		t.Error(got)
	}
}

func TestUsageStaysSmall(t *testing.T) {
	home, old := counts(t), clock
	now := time.Date(2026, 12, 1, 23, 0, 0, 0, time.Local)
	clock = func() time.Time { return now }
	defer func() { clock = old }()
	total := int64(0)
	add := func(what string, bytes int64, direct bool) {
		info := &statistic.TrackerInfo{Metadata: &C.Metadata{Host: what}}
		one := usage.begin(info, direct)
		info.DownloadTotal.Store(bytes)
		usage.end(one)
		total += bytes
	}
	for day := range 40 {
		total = 0
		add("www.youtube.com", 1<<40, day%2 == 0)
		for i := range 1000 {
			add(fmt.Sprintf("site%d.example", i), int64(1000+i), false)
		}
		if got := len(usage.days[dayBefore(0)]); got > mostToday {
			t.Fatal(day, got)
		}
		sum := int64(0)
		for _, one := range usedNow(t, home, 1) {
			sum += one.VPN + one.Direct
		}
		if sum != total {
			t.Fatal("some bytes are lost:", total-sum)
		}
		usage.save()
		now = now.AddDate(0, 0, 1)
	}
	usage.save()
	days, entries := readUsage(filepath.Join(home, usageFile)), 0
	for day, list := range days {
		if entries += len(list); day < "2026-12-12" || list["youtube"].all() != 1<<40 {
			t.Error(day, len(list))
		}
	}
	if len(days) != usageDays-1 || entries > usageDays*mostBefore || len(inFile(home)) > 100_000 {
		t.Error(len(days), entries, len(inFile(home)))
	}
	memory := heapOf(func() map[string]map[string]*used { return readUsage(filepath.Join(home, usageFile)) })
	t.Log(entries, "entries,", len(inFile(home)), "bytes in the file,", memory, "in memory")
	if memory > 500_000 {
		t.Error("too much for an iPhone")
	}
	if got := usedNow(t, home, 30); got["video youtube"].VPN+got["video youtube"].Direct != 29<<40 || got["rest "].VPN == 0 {
		t.Error(got["video youtube"], got["rest "])
	}
	if got := usedNow(t, home, 7)["video youtube"]; got.VPN+got.Direct != 6<<40 {
		t.Error("a week:", got)
	}
	now = now.AddDate(-1, 0, 0) // the clock is wrong for a while
	add("www.youtube.com", 1, false)
	usage.save()
	if got := readUsage(filepath.Join(home, usageFile)); len(got) != 1 {
		t.Error(len(got), "days")
	}
}

func TestADamagedFileOfUsage(t *testing.T) {
	for _, text := range []string{"", "null", "[]", `{"2026-12-28": null}`, `{"2026-12-28": {"youtube": null}}`, `{"2026-12-28": 5}`, "{"} {
		home := t.TempDir()
		_ = os.WriteFile(filepath.Join(home, usageFile), []byte(text), 0o600)
		CountUsage(home, `{"usage": true}`)
		_ = Usage(home, 30)
		usage.save()
		CountUsage(home, `{}`)
	}
}

func BenchmarkCounting(b *testing.B) {
	home := b.TempDir()
	run := func(b *testing.B, on bool) {
		CountUsage(home, fmt.Sprintf(`{"usage": %v}`, on))
		defer CountUsage(home, `{}`)
		near, _ := net.Pipe()
		way := countedWay{adapter.NewProxy(pipes{outbound.NewReject(), near}), true}
		b.ReportAllocs()
		for b.Loop() {
			conn, _ := way.DialContext(b.Context(), &C.Metadata{Host: "static.shop.example.co.uk", DstIP: netip.MustParseAddr("203.0.113.7")})
			conn.Close()
		}
	}
	b.Run("off", func(b *testing.B) { run(b, false) })
	b.Run("on", func(b *testing.B) { run(b, true) })
}

// pipes connects to nothing.
type pipes struct {
	C.ProxyAdapter
	near net.Conn
}

func (p pipes) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	return outbound.NewConn(p.near, p.ProxyAdapter), nil
}
