// Package move hands the connections and the settings of a person from one of their devices to another one, straight
// through the home network. One device shows a code, the other one reads it with the camera or gets it as a text. The code
// has a key for this one time: without it nobody can come in, or understand what goes by.
package move

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Page is what the camera of a phone opens. It has a button that opens the app with the same text. All of it stands after
// #, which a browser does not send.
const Page = "https://alexeyshalaev.github.io/vpn-hub/move/"

const link = "vpnhub://move?"

// Call is what a code holds.
type Call struct {
	Name  string // of the device that shows it
	Gives bool   // that device has something to give, otherwise it waits for something
	at    []string
	key   []byte
}

func (c Call) String() string {
	parts := url.Values{"k": {base64.RawURLEncoding.EncodeToString(c.key)}, "a": {strings.Join(c.at, ",")}, "n": {c.Name}}
	if c.Gives {
		parts.Set("g", "1")
	}
	return Page + "#" + parts.Encode()
}

const mostPlaces, longestName = 4, 40

// Read understands a code and the link of the page.
func Read(text string) (Call, bool) {
	text = strings.TrimSpace(text)
	rest, ok := strings.CutPrefix(text, Page+"#")
	if !ok {
		if rest, ok = strings.CutPrefix(text, link); !ok {
			return Call{}, false
		}
	}
	parts, err := url.ParseQuery(rest)
	if err != nil {
		return Call{}, false
	}
	call := Call{Name: short(parts.Get("n")), Gives: parts.Get("g") == "1"}
	if call.key, err = base64.RawURLEncoding.DecodeString(parts.Get("k")); err != nil || len(call.key) != 16 {
		return Call{}, false
	}
	for _, place := range strings.Split(parts.Get("a"), ",") {
		// only the home network: a code from a stranger must not send anything to the internet
		if address, err := netip.ParseAddrPort(place); err == nil && atHome(address.Addr()) && address.Port() >= 1024 && len(call.at) < mostPlaces {
			call.at = append(call.at, place)
		}
	}
	return call, len(call.at) > 0
}

// short is a name of a device in one line.
func short(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)), " ")
	if letters := []rune(name); len(letters) > longestName {
		name = string(letters[:longestName])
	}
	return name
}

// OneComputer lets both sides be on this computer. Only tests need it.
var OneComputer bool

func atHome(address netip.Addr) bool {
	return address.Is4() && (address.IsPrivate() || address.IsLinkLocalUnicast() || OneComputer && address.IsLoopback())
}

// Home are the addresses of this computer in the home network, the likely ones first. A phone tells its own: Android shows
// them only to Java.
func Home() (at []string) {
	if OneComputer {
		return []string{"127.0.0.1"}
	}
	cards, _ := net.Interfaces()
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || virtual(card.Name) {
			continue
		}
		addresses, _ := card.Addrs()
		for _, one := range addresses {
			if network, err := netip.ParsePrefix(one.String()); err == nil && atHome(network.Addr()) {
				at = append(at, network.Addr().String())
			}
		}
	}
	slices.SortStableFunc(at, func(a, b string) int { return likely(a) - likely(b) })
	return at
}

// virtual are networks inside the computer.
func virtual(card string) bool {
	card = strings.ToLower(card)
	return slices.ContainsFunc([]string{"docker", "br-", "veth", "virbr", "vmnet", "vboxnet", "vmware", "virtualbox", "wg", "tun", "utun"},
		func(start string) bool { return strings.HasPrefix(card, start) })
}

func likely(address string) int {
	return slices.IndexFunc([]string{"192.168.", "10.", "172.", ""}, func(start string) bool { return strings.HasPrefix(address, start) })
}

const self = "move.vpnhub"

// secured lets in only who has the same key: both sides make the same certificate out of it and trust no other one.
func secured(key []byte) (*tls.Config, error) {
	seed := sha256.Sum256(append([]byte("vpnhub-move-1 "), key...))
	private := ed25519.NewKeyFromSeed(seed[:])
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // a television may have a wrong clock
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: self}, DNSNames: []string{self},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0), IsCA: true, BasicConstraintsValid: true, SubjectKeyId: seed[:4],
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	text, err := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if err != nil {
		return nil, err
	}
	mine, err := x509.ParseCertificate(text)
	if err != nil {
		return nil, err
	}
	only := x509.NewCertPool()
	only.AddCert(mine)
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{text}, PrivateKey: private}}, MinVersion: tls.VersionTLS13,
		RootCAs: only, ServerName: self, ClientCAs: only, ClientAuth: tls.RequireAndVerifyClientCert,
		SessionTicketsDisabled: true, Time: func() time.Time { return now },
	}, nil
}

// message is all that the two say to each other, one line each time.
type message struct {
	Name   string          `json:"name,omitempty"`
	Yes    bool            `json:"yes,omitempty"`
	Bundle json.RawMessage `json:"bundle,omitempty"`
}

const longest = 3 << 20

type line struct {
	net.Conn
	in *json.Decoder
}

func newLine(conn net.Conn) *line { return &line{conn, json.NewDecoder(io.LimitReader(conn, longest))} }

func (l *line) hear(within time.Duration) (said message, err error) {
	_ = l.SetReadDeadline(time.Now().Add(within))
	err = l.in.Decode(&said)
	said.Name = short(said.Name)
	return said, err
}

func (l *line) say(what message) error {
	_ = l.SetWriteDeadline(time.Now().Add(toLoad))
	return json.NewEncoder(l).Encode(what)
}

var (
	toGreet  = 10 * time.Second // a stranger gets no more
	toLoad   = 30 * time.Second
	toDecide = 3 * time.Minute // the person at the other device
	codeAge  = 10 * time.Minute
)

// What may go wrong.
var (
	ErrSilent  = errors.New("the other device does not answer")
	ErrRefused = errors.New("the other device has said no")
	ErrLost    = errors.New("the other device has gone")
	ErrClosed  = errors.New("the code is no longer valid")
)

// Wait is a code on the screen. It is good for one guest.
type Wait struct {
	Call
	doors  []net.Listener // one on each address, and none on the others of this device
	places chan struct{}
	came   chan *Guest
	closed chan struct{}
	once   sync.Once
	taken  sync.Mutex
}

const atOnce = 16

// Show begins to wait for the other device. At are the addresses of this one.
func Show(name string, at []string, gives bool) (*Wait, error) {
	call := Call{Name: short(name), Gives: gives, key: make([]byte, 16)}
	_, _ = rand.Read(call.key)
	safe, err := secured(call.key)
	if err != nil {
		return nil, err
	}
	w := &Wait{Call: call, places: make(chan struct{}, atOnce), came: make(chan *Guest, 1), closed: make(chan struct{})}
	for _, address := range at {
		if ip, err := netip.ParseAddr(address); err != nil || !atHome(ip) || len(w.at) == mostPlaces {
			continue
		}
		door, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
		if err != nil {
			continue // the address has just gone
		}
		w.doors, w.at = append(w.doors, door), append(w.at, door.Addr().String())
	}
	if len(w.at) == 0 {
		return nil, ErrSilent
	}
	time.AfterFunc(codeAge, w.Close) // somebody may have photographed it
	for _, door := range w.doors {
		go w.serve(door, safe)
	}
	return w, nil
}

func (w *Wait) serve(door net.Listener, safe *tls.Config) {
	for {
		conn, err := door.Accept()
		if err != nil {
			return
		}
		from, _ := netip.ParseAddrPort(conn.RemoteAddr().String())
		if !atHome(from.Addr().Unmap()) {
			_ = conn.Close()
			continue
		}
		select {
		case w.places <- struct{}{}:
			go func() {
				defer func() { <-w.places }()
				w.greet(tls.Server(conn, safe))
			}()
		default:
			_ = conn.Close()
		}
	}
}

func (w *Wait) lock() {
	for _, door := range w.doors {
		_ = door.Close()
	}
}

// greet lets the first one in who has the key.
func (w *Wait) greet(conn *tls.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), toGreet)
	defer cancel()
	if conn.HandshakeContext(ctx) != nil {
		_ = conn.Close()
		return
	}
	l := newLine(conn)
	said, err := l.hear(toLoad)
	if err != nil || (len(said.Bundle) > 0) == w.Gives || !w.taken.TryLock() { // it stays locked
		_ = conn.Close()
		return
	}
	guest := &Guest{Name: said.Name, Bundle: said.Bundle, wait: w, line: l, heard: make(chan error, 1)}
	go func() {
		said, err := l.hear(toDecide + toLoad) // nothing before the answer, so an end is noticed at once
		if err == nil && !said.Yes {
			err = ErrLost
		}
		guest.heard <- err
	}()
	select {
	case w.came <- guest:
	case <-w.closed:
		_ = conn.Close()
	}
}

// Next waits for the other device.
func (w *Wait) Next(ctx context.Context) (*Guest, error) {
	select {
	case guest := <-w.came:
		w.lock()
		return guest, nil
	case <-w.closed:
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close takes the code back. Who has come in already may stay.
func (w *Wait) Close() {
	w.once.Do(func() {
		close(w.closed)
		w.lock()
	})
}

// Guest is the device that has read the code. It waits for the person at this one.
type Guest struct {
	Name   string
	Bundle json.RawMessage // what it brings, when this device does not give
	wait   *Wait
	line   *line
	heard  chan error
}

// Answer says yes or no. With yes the bundle goes to a guest who has come for it.
func (g *Guest) Answer(yes bool, bundle json.RawMessage) error {
	defer g.line.Close()
	defer g.wait.Close()
	select {
	case <-g.heard:
		return ErrLost
	default:
	}
	answer := message{Name: g.wait.Name, Yes: yes}
	if yes && g.wait.Gives {
		answer.Bundle = bundle
	}
	if err := g.line.say(answer); err != nil {
		return ErrLost
	}
	select {
	case err := <-g.heard:
		if err != nil && answer.Bundle != nil {
			return ErrLost // nobody knows whether it has come
		}
	case <-time.After(toLoad):
	}
	return nil
}

// Meet goes to the device that shows the code. It brings the bundle, or gets one when that device gives.
func Meet(ctx context.Context, call Call, name string, bundle json.RawMessage) (from string, got json.RawMessage, err error) {
	safe, err := secured(call.key)
	if err != nil {
		return "", nil, err
	}
	conn := reach(ctx, call.at, safe)
	if conn == nil {
		return "", nil, ErrSilent
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	l := newLine(conn)
	if call.Gives {
		bundle = nil
	}
	if l.say(message{Name: short(name), Bundle: bundle}) != nil {
		return "", nil, ErrLost
	}
	said, err := l.hear(toDecide)
	switch {
	case err != nil:
		return "", nil, ErrLost
	case !said.Yes:
		return said.Name, nil, ErrRefused
	}
	_ = l.say(message{Yes: true})
	return said.Name, said.Bundle, nil
}

// reach tries all the addresses at once: a computer often has several, and only one is in this network.
func reach(ctx context.Context, at []string, safe *tls.Config) net.Conn {
	ctx, cancel := context.WithTimeout(ctx, toGreet)
	defer cancel()
	found := make(chan net.Conn, len(at))
	for _, place := range at {
		go func() {
			conn, err := (&tls.Dialer{Config: safe}).DialContext(ctx, "tcp4", place)
			if err != nil {
				conn = nil
			}
			found <- conn
		}()
	}
	for left := len(at); left > 0; left-- {
		if conn := <-found; conn != nil {
			go func() {
				for range left - 1 {
					if late := <-found; late != nil {
						_ = late.Close()
					}
				}
			}()
			return conn
		}
	}
	return nil
}
