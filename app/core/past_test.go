package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// internet has sites of every kind, all on this computer, and a network in front of them.
type internet struct {
	down atomic.Bool

	mu    sync.Mutex
	asked []string // names, by every connection
}

// held lets a connection have that many bytes and then holds it, or ends it.
type held struct {
	net.Conn
	left  int
	ends  bool
	pause time.Duration // after every piece, when it is only slow
}

func (h *held) Read(into []byte) (int, error) {
	if h.pause > 0 {
		time.Sleep(h.pause)
		return h.Conn.Read(into[:min(len(into), 1500)])
	}
	if h.left <= 0 {
		if h.ends {
			h.Conn.Close()
		} else {
			_, _ = io.Copy(io.Discard, h.Conn) // until the other end closes it
		}
		return 0, io.ErrUnexpectedEOF
	}
	n, err := h.Conn.Read(into[:min(len(into), h.left)])
	h.left -= n
	return n, err
}

func newInternet(t *testing.T) *internet {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	like := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		DNSNames: []string{"*.example", "www.only.example", "www.youtube.com", "redirector.googlevideo.com", "www.gstatic.com", "www.wikipedia.org", "www.debian.org"},
	}
	raw, err := x509.CreateCertificate(rand.Reader, like, like, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, _ := x509.ParseCertificate(raw)
	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	page := func(size int) []byte { return bytes.Repeat([]byte("page "), size/5) }
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch name, _, _ := strings.Cut(r.Host, "."); name {
		case "small", "smallfrozen":
			_, _ = w.Write(page(6000))
		case "tiny":
			_, _ = w.Write([]byte("ok"))
		case "packed": // it sends a packed page whatever it is asked for
			w.Header().Set("Content-Encoding", "gzip")
			pack := gzip.NewWriter(w)
			_, _ = pack.Write(page(200_000))
			pack.Close()
		case "programs", "browsers": // it refuses these
			if strings.HasPrefix(r.UserAgent(), "Mozilla/") == (name == "browsers") {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write(page(200_000))
		case "refuses":
			w.WriteHeader(http.StatusForbidden)
		case "law":
			w.WriteHeader(http.StatusUnavailableForLegalReasons)
		case "robots":
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
		case "broken":
			w.WriteHeader(http.StatusBadGateway)
		case "region":
			http.Redirect(w, r, "https://big.example/app-unavailable-in-region", http.StatusFound)
		case "moved":
			http.Redirect(w, r, "https://big.example/", http.StatusFound)
		case "plain":
			http.Redirect(w, r, "http://big.example/", http.StatusFound)
		case "redirector":
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write(page(200_000))
		}
	}))
	server.EnableHTTP2 = true
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{raw}, PrivateKey: key}}}
	server.StartTLS()
	silent, err := net.Listen("tcp4", "127.0.0.1:0") // takes connections and says nothing
	if err != nil {
		t.Fatal(err)
	}

	in := &internet{}
	dial, trust, timeout, slow, quiet := pastDial, pastTLS, pastTimeout, pastSlow, pastQuiet
	pastTLS, pastTimeout, pastSlow, pastQuiet = &tls.Config{RootCAs: roots}, 1500*time.Millisecond, 500*time.Millisecond, 700*time.Millisecond
	pastDial = func(ctx context.Context, _, address string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(address)
		in.mu.Lock()
		in.asked = append(in.asked, host)
		in.mu.Unlock()
		if in.down.Load() {
			return nil, &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}
		}
		to := server.Listener.Addr().String()
		switch name, _, _ := strings.Cut(host, "."); name {
		case "nowhere", "only":
			return nil, &net.DNSError{Name: host, IsNotFound: true}
		case "shut":
			return nil, &net.OpError{Op: "dial", Err: os.ErrPermission}
		case "silent":
			to = silent.Addr().String()
		}
		conn, err := net.Dial("tcp4", to)
		if err != nil {
			return nil, err
		}
		switch name, _, _ := strings.Cut(host, "."); name {
		case "frozen", "smallfrozen":
			return &held{Conn: conn, left: 16 << 10}, nil
		case "cut":
			return &held{Conn: conn, left: 16 << 10, ends: true}, nil
		case "slow":
			return &held{Conn: conn, pause: 30 * time.Millisecond}, nil
		}
		return conn, nil
	}
	t.Cleanup(func() {
		pastDial, pastTLS, pastTimeout, pastSlow, pastQuiet = dial, trust, timeout, slow, quiet
		silent.Close()
		server.CloseClientConnections()
		server.Close()
	})
	return in
}

func opensPast(t *testing.T, home, what string) passedOne {
	t.Helper()
	var one passedOne
	if err := json.Unmarshal([]byte(OpensPast(home, what)), &one); err != nil {
		t.Fatal(err)
	}
	return one
}

func TestOpensPast(t *testing.T) {
	newInternet(t)
	for what, want := range map[string]string{
		"big.example": "opens", "small.example": "opens", "tiny.example": "opens", "moved.example": "opens", "only.example": "opens",
		"programs.example": "opens", "browsers.example": "opens",
		"frozen.example": "closed frozen", "smallfrozen.example": "closed frozen", "cut.example": "closed frozen",
		"nowhere.example": "closed dns", "shut.example": "closed connect", "silent.example": "closed tls", "wrong.certificate.test": "closed tls",
		"refuses.example": "refuses", "law.example": "refuses", "region.example": "refuses",
		"robots.example": "unsure robots", "broken.example": "unsure status", "plain.example": "unsure status", "slow.example": "unsure slow",
		"https://Big.example/page?x=1": "opens", "10.0.0.0/8": "unsure address", "203.0.113.7": "unsure address", "nonsense": "unsure address",
		"youtube": "opens", "akamai": "unsure address",
	} {
		t.Run(what, func(t *testing.T) {
			one := opensPast(t, t.TempDir(), what)
			if got := strings.TrimSpace(one.Result + " " + one.Why); got != want {
				t.Errorf("%s, not %s: %+v", got, want, one)
			}
			if enough := one.Bytes >= 32<<10; one.Result == pastOpens && enough == (what == "tiny.example") {
				t.Error("the size is", one.Bytes)
			}
		})
	}
}

// A packed page is small on its way, and only that matters.
func TestAPackedPageIsNotTakenForALargeOne(t *testing.T) {
	newInternet(t)
	if one := opensPast(t, t.TempDir(), "packed.example"); one.Result != pastOpens || one.Bytes > 30<<10 {
		t.Error(one)
	}
}

func TestWithoutNetworkNothingIsKnown(t *testing.T) {
	NetworkIs("a network")
	defer NetworkIs("")
	in, home := newInternet(t), t.TempDir()
	in.down.Store(true)
	if one := opensPast(t, home, "big.example"); one.Result != pastUnsure || one.Why != "network" {
		t.Error(one)
	}
	if OpenedPast(home) != "{}" {
		t.Error("it is remembered")
	}
}

func TestWhatOpensIsRememberedForTheNetwork(t *testing.T) {
	old := clock
	defer func() { clock = old; NetworkIs("") }()
	in, home := newInternet(t), t.TempDir()
	NetworkIs("at home")
	for _, what := range []string{"youtube", "a.big.example", "refuses.example", "broken.example"} {
		opensPast(t, home, what)
	}
	file := filepath.Join(home, pastFile)
	if about, err := os.Stat(file); err != nil || about.Mode().Perm() != 0o600 && runtime.GOOS != "windows" {
		t.Fatal(about, err)
	}
	if text, _ := os.ReadFile(file); strings.Contains(string(text), "at home") || strings.Contains(string(text), "broken") {
		t.Error(string(text))
	}
	known := func() map[string]passedOne {
		out := map[string]passedOne{}
		if err := json.Unmarshal([]byte(OpenedPast(home)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	in.mu.Lock()
	asked := len(in.asked)
	in.mu.Unlock()
	if got := known(); len(got) != 3 || got["youtube"].Result != pastOpens || got["refuses.example"].Result != pastRefuses ||
		got["a.big.example"].Result != pastCloses { // the certificate is not for it
		t.Error(got)
	}
	in.mu.Lock()
	if len(in.asked) != asked {
		t.Error("what is known is asked for again")
	}
	in.mu.Unlock()
	NetworkIs("somewhere else")
	if got := known(); len(got) != 0 {
		t.Error("known in another network:", got)
	}
	opensPast(t, home, "big.example")
	NetworkIs("at home")
	if got := known(); len(got) != 3 {
		t.Error(got)
	}
	clock = func() time.Time { return old().Add(pastLasts + time.Minute) }
	if got := known(); len(got) != 0 {
		t.Error("after a week:", got)
	}
	clock = old
	ForgetUsage(home)
	if _, err := os.Stat(file); err == nil {
		t.Error("the file is there")
	}
}

func TestTheMemoryOfNetworksIsSmall(t *testing.T) {
	home, now := t.TempDir(), clock()
	for i := range pastSites + 20 {
		passed.keep(home, "one", strings.Repeat("a", i+1), passedOne{Result: pastOpens, At: now.Add(time.Duration(i-1000) * time.Second)})
	}
	for i := range pastPlaces + 5 {
		passed.keep(home, strings.Repeat("p", i+1), "x", passedOne{Result: pastOpens, At: now.Add(time.Duration(i-100) * time.Second)})
	}
	if got := passed.known(home, "one"); len(got) != 0 { // the oldest
		t.Error(len(got))
	}
	if len(passed.places) != pastPlaces || passed.places["ppppp"] != nil {
		t.Error(len(passed.places))
	}
}

// While the VPN is on, the check goes where the sites go that are past it, and is not taken for a program.
func TestTheCheckGoesPastTheVPN(t *testing.T) {
	newInternet(t)
	home := counts(t)
	dial := pastDial
	pastDial = nil
	past(t)
	seen := make(chan *C.Metadata, 9)
	tunnel.Proxies()["DIRECT"] = countedWay{seenWay{tunnel.Proxies()["DIRECT"], dial, seen}, true}
	mu.Lock()
	running = true
	mu.Unlock()
	defer func() { mu.Lock(); running = false; mu.Unlock() }()
	if one := opensPast(t, t.TempDir(), "big.example"); one.Result != pastOpens {
		t.Error(one)
	}
	if to := <-seen; to.Host != "big.example" || to.Type != C.INNER || to.DstPort != 443 {
		t.Error(to)
	}
	if got := usedNow(t, home, 1); len(got) > 0 {
		t.Error("counted:", got)
	}
}

type seenWay struct {
	C.Proxy
	dial dialContext
	seen chan *C.Metadata
}

func (w seenWay) DialContext(ctx context.Context, to *C.Metadata) (C.Conn, error) {
	w.seen <- to
	conn, err := w.dial(ctx, "tcp", to.RemoteAddress())
	if err != nil {
		return nil, err
	}
	return outbound.NewConn(conn, w.Proxy), nil
}

// A server of the hub opens other sites than the provider does.
func TestOpensThroughAServer(t *testing.T) {
	in := newInternet(t)
	far := pastDial // the internet as the server sees it
	pastDial = func(context.Context, string, string) (net.Conn, error) {
		t.Error("asked past the VPN")
		return nil, os.ErrPermission
	}
	for what, want := range map[string]string{"big.example": pastOpens, "refuses.example": pastRefuses, "frozen.example": pastCloses, "youtube": pastOpens, "nonsense": pastUnsure} {
		if one := lookThrough(far, what); one.Result != want || want == pastOpens && one.MS == 0 {
			t.Errorf("%s: %+v", what, one)
		}
	}
	in.down.Store(true)
	if one := lookThrough(far, "big.example"); one.Result != pastUnsure || one.Why != "network" {
		t.Error(one)
	}
	dead := `{"servers": [{"id": "s", "connections": [{"proto": "p", "state": "ready", "core":
		{"type": "ss", "server": "127.0.0.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`
	for _, name := range []string{"s/p", "s/another"} {
		var one passedOne
		if err := json.Unmarshal([]byte(OpensThrough(t.TempDir(), dead, "{}", name, "big.example")), &one); err != nil || one.Result != pastUnsure || one.Why != "network" {
			t.Error(name, one, err)
		}
	}
}
