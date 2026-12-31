package setup

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheCheckOfAServerForAHubAtHome(t *testing.T) {
	for name, one := range map[string]struct{ more, want string }{
		"a small new server":     {"", "memory:fix docker:fix"},
		"smaller than for a hub": {"memory=350\ndisk=3000", "memory:fix docker:fix"},
		"too small":              {"disk=1000", "memory:fix disk:stop docker:fix"},
		"a site":                 {"port80=nginx\nport443=nginx", "memory:fix port443:fix docker:fix"},
		"no port for a panel":    {"port8443=a\nport9443=b\nport10443=c", "memory:fix docker:fix"},
		"Docker without Compose": {"memory=2000\ndocker=Docker version 29", ""},
		"no hub to download":     {"ghcr=000\ncertificates=000", "memory:fix docker:fix"},
		"no VPN to download":     {"dockerhub=403\nspare=000", "memory:fix docker:fix downloads:stop"},
		"a hub is there":         {"hub=https://203.0.113.7:9443\nworks=1", "hub:stop"},
		"a hub is on its way":    {"hub=https://203.0.113.7:8443\nbegun=https fail", "hub:stop"},
		"data of an earlier hub": {"left=1", "memory:fix docker:fix"},
	} {
		if got := levels(factsOf(small+one.more).findings(false, true)); got != one.want {
			t.Errorf("%s: got  %s\nwant %s", name, got, one.want)
		}
	}
}

func TestAServerForAHubAtHome(t *testing.T) {
	wasPublic, wasAgain := public, lookAgain
	public, lookAgain = func(netip.Addr) bool { return true }, time.Millisecond
	t.Cleanup(func() { public, lookAgain = wasPublic, wasAgain })
	s := newServer(t)
	extra, answer, states := "", "started\n", []string{}
	s.do = func(command, in string) (string, int) {
		switch {
		case command == "id -u":
			return "0\n", 0
		case strings.Contains(in, "Looks at a server"):
			return small + extra, 0
		case strings.Contains(in, "setsid nohup"):
			return answer, 0
		case strings.Contains(in, "cat user key"):
			return "ubuntu\n-----BEGIN KEY-----\nsecret\n-----END KEY-----\n", 0
		}
		now := states[0]
		if len(states) > 1 {
			states = states[1:]
		}
		return now, 0
	}
	const quiet = "==log\nall is well\n"
	said, end := []string{"vpn run", "vpn ok", "xray run", "awg run", "xray ok", "awg fail Мало места"}, error(nil)
	var got, environment string
	hub := Hub{Address: "127.0.0.1:20000", Cookie: "hub=1", Run: func(_ context.Context, program string, with []string, in io.Reader, line func(string)) error {
		text, _ := io.ReadAll(in)
		got, environment = string(text), strings.Join(with, " ")
		if !strings.Contains(program, "HUB_COOKIE") || strings.Contains(program, "\r") {
			t.Error("this is not finish.py")
		}
		for _, one := range said {
			line(one)
		}
		return end
	}}
	add := func(w Wish) (string, State, error) {
		var last State
		var seen []string
		err := Add(t.Context(), hub, s.Access, w, func(now State) {
			last = now
			var steps []string
			for _, one := range now.Steps {
				steps = append(steps, one.ID+":"+one.State)
			}
			if text := strings.Join(steps, " "); !slices.Contains(seen, text) {
				seen = append(seen, text)
			}
		})
		return strings.Join(seen, "\n"), last, err
	}

	states = []string{"alive=1\nstep=server run\n" + quiet, "step=server run\nstep=server ok\nstep=end ok\n" + quiet}
	seen, last, err := add(Wish{Language: "ru"})
	if err != nil || !last.Done || last.Running {
		t.Fatalf("%v %+v", err, last)
	}
	if want := `server:run vpn:wait xray:wait awg:wait
server:ok vpn:wait xray:wait awg:wait
server:ok vpn:run xray:wait awg:wait
server:ok vpn:ok xray:wait awg:wait
server:ok vpn:ok xray:run awg:wait
server:ok vpn:ok xray:run awg:run
server:ok vpn:ok xray:ok awg:run
server:ok vpn:ok xray:ok awg:fail`; seen != want {
		t.Errorf("it was told as\n%s", seen)
	}
	if environment != "HUB=127.0.0.1:20000 HUB_COOKIE=hub=1 SSH_USER=ubuntu" {
		t.Error(environment)
	}
	plan, key, _ := strings.Cut(got, "\n")
	if !strings.HasPrefix(key, "-----BEGIN KEY-----\nsecret") || !strings.Contains(plan, `"location":"Нидерланды"`) || !strings.Contains(plan, `"ip":"127.0.0.1"`) {
		t.Errorf("the hub gets %s", got)
	}
	sent := ""
	for _, one := range s.heard {
		if strings.Contains(one, "setsid nohup") {
			sent = one
		}
	}
	if !strings.Contains(sent, "folder=/var/lib/vpnhub-server\n") || !strings.Contains(sent, "only=server\n") || strings.Contains(sent, "cat >'secret'") {
		t.Error("the server gets a hub and not only a VPN")
	}

	// the work goes on after the app was closed in the middle
	answer = "running\n"
	if _, last, err = add(Wish{}); err != nil || !last.Done {
		t.Errorf("%v %+v", err, last)
	}
	answer = "started\n"

	said, end = []string{"vpn run", "vpn fail"}, errors.New("exit status 1")
	if _, last, err = add(Wish{}); id(err) != "vpn_home" || last.Done {
		t.Errorf("%v %+v", err, last)
	}
	said = []string{"vpn ok", "xray fail Мало места", "awg fail"}
	if _, _, err = add(Wish{}); id(err) != "protocol" {
		t.Error(err)
	}
	said = nil
	if _, _, err = add(Wish{}); id(err) != "unknown" {
		t.Error(err)
	}
	states = []string{"step=server run\nstep=server fail\n" + quiet}
	if _, last, err = add(Wish{}); id(err) != "server" || last.Log != "all is well" {
		t.Errorf("%v %+v", err, last)
	}
	extra = "system=astra\n" // nobody has agreed to an unknown one
	if _, _, err = add(Wish{}); id(err) != "changed" {
		t.Error(err)
	}
}
