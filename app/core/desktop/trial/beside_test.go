//go:build trial && !phone

package trial

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/tunnelserver"
	amnezia "github.com/metacubex/amneziawg-go/device"
	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/metacubex/gvisor/pkg/tcpip/header"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv4"
	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/tcp"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/udp"
	wgDevice "github.com/metacubex/wireguard-go/device"
	D "github.com/miekg/dns"
)

// company is another VPN: a WireGuard server with a network, a site and a DNS server inside. The computer connects to it
// with the usual WireGuard of its system, see companyOn of every system.
type company struct {
	port            int
	private, public []byte // the key of the computer, the key of the server
	internet        *vpnServer

	mu    sync.Mutex
	asked []string
}

const (
	companyCard  = "corp0"
	companyDNS   = "10.77.0.53"
	companySite  = "10.77.1.10"
	companyZone  = "corp.example"        // the VPN tells the system about it
	declaredName = "wiki." + companyZone //
	secretName   = "build.other.example" // nobody tells the system about this one
	farServer    = "203.0.113.7"         // the server of a second connection, nothing answers there
	farPeer      = farServer + ":51820"
)

func openCompany(t *testing.T, internet *vpnServer) *company {
	t.Helper()
	const mtu, nic = 1280, 1
	network := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	inside := tunnelserver.NewEnd(mtu)
	check := func(err tcpip.Error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(network.CreateNIC(nic, inside.Link))
	network.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: nic})
	at := func(ip string, port uint16) tcpip.FullAddress {
		address := tcpip.AddrFromSlice(net.ParseIP(ip).To4())
		_ = network.AddProtocolAddress(nic, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: address.WithPrefix()}, stack.AddressProperties{})
		return tcpip.FullAddress{NIC: nic, Addr: address, Port: port}
	}

	c := &company{internet: internet}
	site, err := gonet.ListenTCP(network, at(companySite, 80), ipv4.ProtocolNumber)
	must(t, err)
	go func() {
		_ = http.Serve(site, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "inside") }))
	}()
	place := at(companyDNS, 53)
	names, err := gonet.DialUDP(network, &place, nil, ipv4.ProtocolNumber)
	must(t, err)
	go func() { _ = (&D.Server{PacketConn: names, Handler: c}).ActivateAndServe() }()

	serverPrivate, serverPublic := tunnelserver.Keys(t)
	clientPrivate, clientPublic := tunnelserver.Keys(t)
	device := amnezia.NewDevice(inside, &tunnelserver.Port{}, wgDevice.NewLogger(wgDevice.LogLevelError, "company "), 0)
	t.Cleanup(device.Close)
	must(t, device.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=0\npublic_key=%s\nallowed_ip=10.77.0.2/32\n",
		hex.EncodeToString(serverPrivate), hex.EncodeToString(clientPublic))))
	must(t, device.Up())
	state, err := device.IpcGet()
	must(t, err)
	for line := range strings.Lines(state) {
		_, _ = fmt.Sscanf(line, "listen_port=%d", &c.port)
	}
	c.private, c.public = clientPrivate, serverPublic
	return c
}

func (c *company) ServeDNS(w D.ResponseWriter, question *D.Msg) {
	name := strings.ToLower(strings.TrimSuffix(question.Question[0].Name, "."))
	c.mu.Lock()
	if !slices.Contains(c.asked, name) {
		c.asked = append(c.asked, name)
	}
	c.mu.Unlock()
	answer := new(D.Msg).SetReply(question)
	address := ""
	switch {
	case name == declaredName || name == secretName:
		address = companySite
	case strings.HasSuffix(name, ".example"):
		answer.Rcode = D.RcodeNameError
	case question.Question[0].Qtype == D.TypeA: // the rest of the internet, as the servers of companies do
		address, _ = c.internet.resolve(name)
	}
	if address != "" && question.Question[0].Qtype == D.TypeA {
		record, _ := D.NewRR(name + ". 300 IN A " + address)
		answer.Answer = append(answer.Answer, record)
	}
	_ = w.WriteMsg(answer)
}

func (c *company) heard() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.asked)
}

// settings is the file that people get from a company. A Mac and Linux read it without the lines for wg-quick.
func (c *company) settings(t *testing.T, quick bool, networks, zone string) string {
	t.Helper()
	text := base64.StdEncoding.EncodeToString
	_, stranger := tunnelserver.Keys(t)
	lines := []string{"[Interface]", "PrivateKey = " + text(c.private)}
	if quick {
		names := companyDNS
		if zone != "" {
			names += ", " + zone
		}
		lines = append(lines, "Address = 10.77.0.2/32", "DNS = "+names)
	}
	lines = append(lines, "[Peer]", "PublicKey = "+text(c.public), "AllowedIPs = "+networks, fmt.Sprintf("Endpoint = 127.0.0.1:%d", c.port),
		"[Peer]", "PublicKey = "+text(stranger), "AllowedIPs = 10.78.0.0/24", "Endpoint = "+farPeer, "PersistentKeepalive = 1")
	file := filepath.Join(t.TempDir(), companyCard+".conf")
	must(t, os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return file
}

const companyNetwork = "10.77.0.0/16"

// TestBesideAnotherVPN runs before the test that removes the app.
func TestBesideAnotherVPN(t *testing.T) {
	card := defaultCard(t)
	server := &vpnServer{card: card}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub := openHub(t, "127.0.0.1", port)
	other := openCompany(t, server)
	w := openWindow(t)
	state, _ := json.Marshal(map[string]any{
		"hubs":   []any{map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
		"active": "hub-trial", "lan": true, "language": "ru",
	})
	w.ask("save", string(state))
	w.ask("refresh", "hub-trial")
	defer func() {
		companyOff(t)
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		w.ask("save", `{"hubs": []}`)
		w.ask("forget", "hub-trial")
		if t.Failed() {
			events := ""
			must(t, json.Unmarshal(w.ask("journal", nil), &events))
			t.Logf("journal:\n%s", events)
		}
	}()

	// soon gives the systems the time to notice a change, and the caches the time to forget
	shown := false
	soon := func(t *testing.T, what string, ok func() (bool, string)) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			good, got := ok()
			if good {
				t.Logf("%s after %.1f s: %s", what, time.Since(started).Seconds(), got)
				return
			}
			if time.Since(started) > 30*time.Second {
				t.Errorf("not %s: %s, beside: %q", what, got, w.status().Core.Beside)
				if !shown {
					t.Log(network())
				}
				shown = true
				return
			}
		}
	}
	opens := func(t *testing.T, name string) {
		t.Helper()
		soon(t, name+" opens", func() (bool, string) {
			code, ip := curl("http://" + name)
			return code == "200" && ip == companySite, code + " " + ip
		})
	}
	throughUs := func(t *testing.T) {
		t.Helper()
		soon(t, "the internet goes through us", func() (bool, string) {
			before := server.count("example.com")
			code, ip := curl("https://example.com", "-I")
			return code == "200" && strings.HasPrefix(ip, "198.18.") && server.count("example.com") > before, code + " " + ip
		})
	}
	asBefore := func(t *testing.T) {
		t.Helper()
		soon(t, "the internet is as before", func() (bool, string) {
			code, ip := curl("https://example.com", "-I")
			return code == "200" && !strings.HasPrefix(ip, "198.18."), code + " " + ip
		})
	}
	sees := func(t *testing.T, want string) {
		t.Helper()
		soon(t, fmt.Sprintf("the app says %q", want), func() (bool, string) { got := w.status().Core.Beside; return got == want, got })
	}

	// keepsSecret opens a site that nobody has opened yet
	keepsSecret := func(t *testing.T, site string) {
		t.Helper()
		if code, _ := curl("https://"+site, "-I"); code == "000" {
			t.Error("does not open: ", site)
		}
		time.Sleep(3 * time.Second)
		if heard := other.heard(); slices.Contains(heard, site) {
			t.Error("the other VPN knows what was opened: ", heard)
		} else {
			t.Log("the other VPN was asked for: ", heard)
		}
	}

	t.Run("without ours", func(t *testing.T) {
		companyOn(t, other, companyNetwork, companyZone)
		opens(t, companySite)
		opens(t, declaredName)
	})
	t.Run("the other one is on already", func(t *testing.T) {
		w.ask("start", nil)
		w.until("on", working)
		sees(t, "split")
		opens(t, companySite)
		opens(t, declaredName)
		throughUs(t)
		opens(t, secretName)
	})
	t.Run("it has a name and stays on", func(t *testing.T) {
		soon(t, "named", func() (bool, string) {
			others := w.status().Core.Others
			return len(others) == 1 && others[0].Name == "WireGuard" && others[0].Tunnel == companyCard && !others[0].Clashes, fmt.Sprintf("%+v", others)
		})
		// it is not in the way, and the rest are no VPNs at all
		for _, what := range []string{w.status().Core.Others[0].Card, companyCard, "WireGuardTunnel$" + companyCard, "Dnscache", "VPNHub", "vpn-hub.service", "../x", ""} {
			if _, err := w.try("otherOff", what); err == "" {
				t.Errorf("the service turned %q off", what)
			} else {
				t.Logf("%q: %s", what, err)
			}
		}
		opens(t, companySite)
		throughUs(t)
	})
	t.Run("its own connection goes past ours", func(t *testing.T) {
		soon(t, "seen", func() (bool, string) {
			var list []struct{ Site, Way string }
			text := ""
			must(t, json.Unmarshal(w.ask("connections", nil), &text))
			must(t, json.Unmarshal([]byte(text), &list))
			for _, one := range list {
				if strings.Contains(one.Site, farServer) {
					return one.Way == "DIRECT", one.Way
				}
			}
			return false, fmt.Sprint(list)
		})
	})
	t.Run("a rule of the system for a name", func(t *testing.T) {
		if !nameRule(t, "other.example", true) {
			t.Skip("only Windows has them")
		}
		defer nameRule(t, "other.example", false)
		time.Sleep(12 * time.Second)
		opens(t, secretName)
		throughUs(t)
		keepsSecret(t, "www.debian.org")
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		opens(t, secretName)
		asBefore(t)
		w.ask("start", nil)
		w.until("on", working)
		opens(t, secretName)
		throughUs(t)
	})
	t.Run("a rule of the system for all names", func(t *testing.T) {
		if !nameRule(t, "", true) {
			t.Skip("only Windows has them")
		}
		defer nameRule(t, "", false)
		time.Sleep(12 * time.Second)
		sees(t, "names")
		if code, _ := curl("https://www.kernel.org", "-I"); code != "000" {
			t.Error("the app says that no site opens, and this one does")
		}
		if heard := other.heard(); slices.Contains(heard, "www.kernel.org") {
			t.Error("the other VPN knows what was opened: ", heard)
		}
		nameRule(t, "", false)
		sees(t, "split")
		opens(t, declaredName)
		throughUs(t)
	})
	t.Run("the other one goes and comes back", func(t *testing.T) {
		companyOff(t)
		sees(t, "")
		throughUs(t)
		if code, _ := curl("http://" + declaredName); code == "200" {
			t.Error("still there")
		}
		companyOn(t, other, companyNetwork, companyZone)
		sees(t, "split")
		opens(t, declaredName)
		opens(t, secretName)
		throughUs(t)
	})
	t.Run("it tells the system no names", func(t *testing.T) {
		companyOff(t)
		companyOn(t, other, companyNetwork, "")
		sees(t, "split")
		opens(t, declaredName)
		opens(t, secretName)
		throughUs(t)
	})
	t.Run("ours goes and comes back", func(t *testing.T) {
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		opens(t, companySite)
		asBefore(t)
		w.ask("start", nil)
		w.until("on", working)
		opens(t, declaredName)
		throughUs(t)
	})
	t.Run("the other one learns nothing", func(t *testing.T) {
		keepsSecret(t, "www.wikipedia.org")
		if heard := fmt.Sprint(other.heard()); strings.Contains(heard, "vpn-hub-") {
			t.Error("the other VPN hears how we test Windows: ", heard)
		}
	})
	t.Run("both want everything", func(t *testing.T) {
		// one of the two has the internet, and the app tells which one
		honest := func(t *testing.T) {
			t.Helper()
			soon(t, "the app says it", func() (bool, string) { got := w.status().Core.Beside; return got == "both" || got == "theirs", got })
			time.Sleep(3 * time.Second)
			for range 20 {
				if w.status().Core.Health != "checking" {
					break
				}
				time.Sleep(time.Second)
			}
			health := w.status().Core.Health
			t.Log("health: ", health)
			if w.status().Core.Beside == "both" && health == "ok" {
				throughUs(t)
				return
			}
			before := server.count("example.com")
			code, ip := curl("https://example.com", "-I")
			t.Logf("not ours: %s %s", code, ip)
			if code == "200" && server.count("example.com") > before {
				t.Error("it goes through us")
			}
		}
		companyOff(t)
		companyOn(t, other, allTraffic, "")
		t.Run("ours was first", honest)
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		companyOff(t)
		companyOn(t, other, allTraffic, "")
		w.ask("start", nil)
		w.until("on", func(s status) bool { return s.State == "on" })
		t.Run("ours was second", honest)
		companyOff(t)
		sees(t, "")
		throughUs(t)
	})
	t.Run("the person turns the other one off", func(t *testing.T) {
		for how, on := range map[string]func(*testing.T){
			"made by hand": func(t *testing.T) { companyOn(t, other, allTraffic, "") },
			"as usual":     func(t *testing.T) { companyAsUsual(t, other) },
		} {
			t.Run(how, func(t *testing.T) {
				defer companyOff(t)
				on(t)
				soon(t, "in the way", func() (bool, string) {
					others := w.status().Core.Others
					return len(others) == 1 && others[0].Clashes && others[0].Stops && others[0].Tunnel == companyCard, fmt.Sprintf("%+v", others)
				})
				t.Logf("beside: %q, health: %q", w.status().Core.Beside, w.status().Core.Health)
				if others := w.status().Core.Others; len(others) == 1 {
					w.ask("otherOff", others[0].Card)
				}
				sees(t, "")
				throughUs(t)
				if !companyStays(t) {
					t.Error("the settings of the other VPN are gone or changed")
				}
				w.ask("stop", nil)
				w.until("off", func(s status) bool { return s.State == "off" })
				if how == "as usual" { // nothing of the other one is left, also without ours
					asBefore(t)
				}
				w.ask("start", nil)
				w.until("on", working)
			})
		}
	})
	t.Run("AmneziaVPN is named and left to its own program", func(t *testing.T) {
		if os.Getenv("AMNEZIA") == "" {
			t.Skip("it is not installed, see the workflow")
		}
		defer amneziaOff(t)
		amneziaOn(t, other)
		seen := func() (bool, string) {
			others := w.status().Core.Others
			return len(others) == 1 && others[0].Name == "AmneziaVPN" && others[0].Clashes && !others[0].Stops, fmt.Sprintf("%+v", others)
		}
		soon(t, "named", seen)
		others := w.status().Core.Others
		if len(others) != 1 {
			return
		}
		if _, err := os.Stat(others[0].Open); err != nil {
			t.Error("the program to open: ", err)
		}
		if _, err := w.try("otherOff", others[0].Card); err == "" {
			t.Error("the service turned it off")
		}
		time.Sleep(3 * time.Second)
		if still, what := seen(); !still {
			t.Error("it is not as it was: ", what)
		}
		amneziaOff(t)
		sees(t, "")
		throughUs(t)
	})
}

// wg runs a program with the rights of an administrator.
func wg(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("sudo", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
}
