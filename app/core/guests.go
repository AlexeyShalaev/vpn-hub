//go:build !android

package core

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	athome "github.com/AlexeyShalaev/vpn-hub/app/core/home"
	"github.com/metacubex/mihomo/adapter/inbound"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/auth"
	C "github.com/metacubex/mihomo/constant"
	authStore "github.com/metacubex/mihomo/listener/auth"
	"github.com/metacubex/mihomo/listener/http"
	"github.com/metacubex/mihomo/listener/socks"
	"github.com/metacubex/mihomo/transport/socks4"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
)

// Guests lets devices into the VPN that cannot have the app: a games console, a television, the phone of a visitor. It is a
// proxy (HTTP and SOCKS5) for the home network with a password of its own. Many consoles and televisions have no place for
// a password, so the person can also let one in by the number of its network card.
//
// Guests see the internet like the programs of this computer, but neither this computer nor the networks around it, and
// nothing of the person's own connections. In another network the door stays shut until the person opens it there too.
type Guests struct {
	Port     int      `json:"port"`
	Password string   `json:"password"`
	Known    []string `json:"known"` // numbers of network cards that come in without the password
}

const (
	guestsFile    = "guests.json"
	guestPatience = 15 * time.Second // to say who it is and where it goes
	guestLately   = 10 * time.Minute // how long the window shows who has come
	mostGuests    = 64               // devices that are remembered
	mostPlaces    = 20
	leastPassword = 10
)

// Tests replace them.
var (
	besideMe  = athome.Beside
	routerNow = homeRouter
	hardware  = hardwareOf
)

type guest struct {
	Card string `json:"card"` // the number, empty when the system does not tell it
	At   string `json:"at"`   // the address
	In   bool   `json:"in"`   // it has got in, otherwise it had no password or a wrong one
	seen time.Time
}

var guests struct {
	sync.Mutex
	home  string
	asked Guests
	open  net.Listener
	busy  bool
	came  map[string]guest // by address
	calls map[net.Conn]bool

	places []string  // where the person has opened the door
	here   string    // this network
	looked time.Time // when it was found out
	mine   netip.Prefix
}

func guestsOf(settingsJSON string) Guests {
	var set struct {
		Guests Guests `json:"guests"`
	}
	_ = json.Unmarshal([]byte(settingsJSON), &set)
	return set.Guests
}

// WantsGuests tells whether others have to reach this computer.
func WantsGuests(settingsJSON string) bool { return guestsOf(settingsJSON).Port != 0 }

// LetGuests takes the choices of the person. The door itself is open only while the VPN is on, but the network where it was
// asked for is remembered at once.
func LetGuests(folder, settingsJSON string) {
	mu.Lock()
	defer mu.Unlock()
	guests.Lock()
	defer guests.Unlock()
	moveGuests(folder, guestsOf(settingsJSON))
}

// GuestsHere opens the door in this network too.
func GuestsHere() {
	lookAtHome()
	guests.Lock()
	defer guests.Unlock()
	addPlace()
}

// moveGuests: the caller holds mu and guests.
func moveGuests(folder string, asked Guests) {
	if guests.home != folder {
		guests.home, guests.places = folder, nil
		if text, err := os.ReadFile(filepath.Join(folder, guestsFile)); err == nil {
			_ = json.Unmarshal(text, &guests.places)
		}
	}
	if asked.Port == 0 {
		shutGuests()
		if len(guests.places) > 0 {
			guests.places = nil
			_ = os.Remove(filepath.Join(folder, guestsFile))
		}
		return
	}
	if len(guests.places) == 0 {
		guests.here, guests.mine = thisHome()
		guests.looked = time.Now()
		addPlace()
	}
	if !running {
		return
	}
	before := guests.asked
	same := guests.open != nil && asked.Port == before.Port && asked.Password == before.Password
	if same && !slices.ContainsFunc(before.Known, func(one string) bool { return !slices.Contains(asked.Known, one) }) {
		guests.asked = asked // nobody has to leave
		return
	}
	shutGuests()
	if asked.Port < 1024 || asked.Port > 65535 || len(asked.Password) < leastPassword {
		note("the proxy for guests: a wrong port or a weak password")
		guests.busy = true
		return
	}
	var err error
	for try := range 4 {
		if guests.open, err = net.Listen("tcp4", fmt.Sprint(guestsAt, ":", asked.Port)); err == nil {
			break
		}
		if guests.open = nil; try < 3 {
			time.Sleep(200 * time.Millisecond) // the previous one may still hold the port
		}
	}
	if err != nil {
		note("the proxy for guests: %v", err)
		guests.busy = true
		return
	}
	guests.asked, guests.came, guests.calls = asked, map[string]guest{}, map[net.Conn]bool{}
	go serveGuests(guests.open)
}

// guestsAt is every address: the one at home changes, and lets decides about each connection. Tests stay on the computer.
var guestsAt = "0.0.0.0"

// shutGuests also ends what they have open. The caller holds guests.
func shutGuests() {
	if guests.open != nil {
		_ = guests.open.Close()
	}
	for call := range guests.calls {
		_ = call.Close()
	}
	guests.open, guests.busy, guests.asked, guests.came, guests.calls = nil, false, Guests{}, nil, nil
}

func closeGuests() {
	guests.Lock()
	defer guests.Unlock()
	shutGuests()
}

// lookAtHome finds out which network this is. A router that does not answer takes seconds, so nobody holds guests meanwhile.
func lookAtHome() {
	here, mine := thisHome()
	guests.Lock()
	defer guests.Unlock()
	guests.looked, guests.here, guests.mine = time.Now(), here, mine
}

// renewHome does it from time to time. Who does not wait goes on with what was known before.
func renewHome(wait bool) {
	guests.Lock()
	never, old := guests.looked.IsZero(), time.Since(guests.looked) > 10*time.Second
	if old {
		guests.looked = time.Now() // one is enough
	}
	guests.Unlock()
	if old && (wait || never) {
		lookAtHome()
	} else if old {
		go lookAtHome()
	}
}

func thisHome() (here string, mine netip.Prefix) {
	router := routerNow()
	if !router.IsValid() {
		return "", mine
	}
	number := hardware(router)
	if number == "" { // without it any network with the same address would do
		return "", mine
	}
	sum := sha256.Sum256([]byte(router.String() + " " + number))
	return hex.EncodeToString(sum[:8]), besideMe(router)
}

// addPlace: the caller holds guests.
func addPlace() {
	if guests.here == "" || slices.Contains(guests.places, guests.here) {
		return
	}
	if guests.places = append(guests.places, guests.here); len(guests.places) > mostPlaces {
		guests.places = guests.places[1:]
	}
	text, _ := json.Marshal(guests.places)
	if err := WriteFile(filepath.Join(guests.home, guestsFile), text); err != nil {
		note("the proxy for guests: %v", err)
	}
}

func serveGuests(open net.Listener) {
	for {
		call, err := open.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go func() {
			defer call.Close()
			if store := lets(call, open); store != nil {
				serveGuest(call, store)
				guests.Lock()
				delete(guests.calls, call)
				guests.Unlock()
			}
		}()
	}
}

// lets decides about one connection: nil for nobody from this home, otherwise how it has to prove itself.
func lets(call net.Conn, open net.Listener) auth.AuthStore {
	from, to := tcpAddress(call.RemoteAddr()), tcpAddress(call.LocalAddr())
	number := hardware(from)
	if strings.Trim(number, "0:") == "" {
		number = ""
	}
	renewHome(true)
	guests.Lock()
	defer guests.Unlock()
	if guests.open != open || !slices.Contains(guests.places, guests.here) || guests.mine.Addr() != to || !guests.mine.Contains(from) {
		return nil
	}
	for at, one := range guests.came {
		if time.Since(one.seen) > guestLately {
			delete(guests.came, at)
		}
	}
	known := number != "" && slices.Contains(guests.asked.Known, number)
	one, was := guests.came[from.String()]
	if !was && len(guests.came) >= mostGuests {
		return nil
	}
	guests.came[from.String()] = guest{number, from.String(), known || one.In && one.Card == number, time.Now()}
	guests.calls[call] = true
	if known {
		return authStore.Nil
	}
	return authStore.NewAuthStore(guestDoor{guests.asked.Password, from.String()})
}

func tcpAddress(address net.Addr) netip.Addr {
	if at, ok := address.(*net.TCPAddr); ok {
		return at.AddrPort().Addr().Unmap()
	}
	return netip.Addr{}
}

// guestDoor asks for the password.
type guestDoor struct{ password, from string }

func (d guestDoor) Users() []string { return []string{DoorUser} }

func (d guestDoor) Verify(user, password string) bool {
	yes := strings.EqualFold(user, DoorUser) && subtle.ConstantTimeCompare([]byte(password), []byte(d.password)) == 1
	if yes {
		guests.Lock()
		defer guests.Unlock()
		if one, ok := guests.came[d.from]; ok {
			one.In = true
			guests.came[d.from] = one
		}
	}
	return yes
}

func serveGuest(call net.Conn, store auth.AuthStore) {
	_ = call.SetDeadline(time.Now().Add(guestPatience))
	first := N.NewBufferedConn(call)
	head, err := first.Peek(1)
	if err != nil {
		return
	}
	way := guestTunnel{tunnel.Tunnel, call}
	about := []inbound.Addition{inbound.WithInName(guestRules), inbound.WithSpecialRules(guestRules)}
	switch head[0] {
	case socks4.Version:
		socks.HandleSocks4(first, way, store, about...)
	case socks5.Version: // no UDP: its part of SOCKS5 does not ask for the password
		socks.HandleSocks5(first, way, store, about...)
	default:
		http.HandleConn(first, way, store, about...)
	}
}

// guestTunnel stands before the core: whoever comes here has said who it is.
type guestTunnel struct {
	C.Tunnel
	call net.Conn
}

func (t guestTunnel) HandleTCPConn(conn net.Conn, m *C.Metadata) {
	_ = t.call.SetDeadline(time.Time{})
	if !forGuests(m) {
		_ = conn.Close()
		return
	}
	t.Tunnel.HandleTCPConn(conn, m)
}

func init() { guestsNow = guestsStatus }

// guestsStatus is nil while the person wants no guests or the VPN is off.
func guestsStatus() any {
	guests.Lock()
	open, busy := guests.open != nil, guests.busy
	guests.Unlock()
	if busy {
		return map[string]any{"state": "busy"}
	}
	if !open {
		return nil
	}
	renewHome(false)
	guests.Lock()
	defer guests.Unlock()
	state, at := "open", ""
	if guests.mine.IsValid() {
		at = guests.mine.Addr().String()
	}
	if at == "" {
		state = "alone" // no home network
	} else if !slices.Contains(guests.places, guests.here) {
		state = "elsewhere"
	}
	came := []guest{}
	for _, one := range guests.came {
		if time.Since(one.seen) < guestLately {
			came = append(came, one)
		}
	}
	slices.SortFunc(came, func(a, b guest) int { return strings.Compare(a.At, b.At) })
	return map[string]any{"state": state, "at": at, "came": came}
}
