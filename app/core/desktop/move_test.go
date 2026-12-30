package desktop

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/move"
)

const twoOwn = `[{"id": "own-work1", "name": "Work", "on": true, "networks": ["10.66.0.0/24"], "names": [], "dns": [], "core": {"type": "wireguard", "server": "192.0.2.7", "port": 51820, "ip": "10.66.0.2",
		"private-key": "YAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=", "public-key": "YAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="}},
	{"id": "own-riga1", "name": "Riga", "on": true, "networks": ["0.0.0.0/0"], "names": [], "dns": [], "core": {"type": "trojan", "server": "riga.example.com", "port": 443, "password": "p", "sni": "riga.example.com"}}]`

type ended struct {
	code int
	out  string
}

// waiting runs a command that shows a link, and gives the link before the command ends.
func (pc *computer) waiting(args ...string) (move.Call, <-chan ended) {
	pc.t.Helper()
	read, write := io.Pipe()
	var out strings.Builder
	own, end := pc.io, make(chan ended, 1)
	own.Out, own.Err = &out, write
	go func() {
		code := cli.Run(args, "1.2.3", own)
		_ = write.Close()
		end <- ended{code, out.String()}
	}()
	lines := bufio.NewReader(read)
	link, _ := lines.ReadString('\n')
	go func() { _, _ = io.Copy(io.Discard, lines) }()
	call, ok := move.Read(link)
	if !ok {
		pc.t.Fatalf("not a link: %q", link)
	}
	return call, end
}

func TestMovingFromATerminal(t *testing.T) {
	move.OneComputer = true
	t.Cleanup(func() { move.OneComputer = false })
	pc := newComputer(t)
	pc.expect(pc.run(2, "move", "give"), "--yes")
	pc.run(2, "move", "give", "https://hub.example.com", "--yes")
	pc.run(2, "move", "--yes")
	pc.run(2, "move", "take", "--only", "hubs", "--yes")
	if pc.letIn != 0 {
		t.Error("the firewall is open and nobody listens")
	}

	// the other device brings its connections and settings
	call, end := pc.waiting("move", "take", "--yes", "--json")
	bundle := `{"vpnHubParcel": 1, "own": ` + twoOwn + `, "subs": [{"id": "sub-1", "name": "Seller", "url": "https://seller.example.com/a"}],
		"settings": {"vpnHubSettings": 1, "sites": ["shop.example"], "lists": ["ru"], "proxy": {"on": true}, "hubs": []}, "hubs": []}`
	from, _, err := move.Meet(t.Context(), call, "Pixel", json.RawMessage(bundle))
	if got := <-end; err != nil || got.code != 0 || from == "" {
		t.Fatal(err, from, got)
	} else if out := map[string]any{}; json.Unmarshal([]byte(got.out), &out) != nil || out["device"] != "Pixel" || len(out["added"].([]any)) != 2 || out["settings"] != true {
		t.Fatal(got.out)
	}
	if pc.letIn != 1 {
		t.Error("the firewall:", pc.letIn)
	}
	pc.expect(pc.state(), "shop.example", "own-riga1", "seller.example.com", "secret-token", "secret-password", `"future"`)
	if strings.Contains(pc.state(), "old.example") {
		t.Error("the settings are still the old ones")
	}

	// now they go to another computer that shows a link
	w, err := move.Show("Laptop", move.Home(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	pc.expect(pc.run(2, "move", "take", w.String(), "--yes"), "take")
	brought := make(chan string, 1)
	go func() {
		if guest, err := w.Next(t.Context()); err == nil {
			_ = guest.Answer(true, nil)
			brought <- string(guest.Bundle)
		}
	}()
	pc.expect(pc.run(0, "move", "give", w.String(), "--yes"), "Given to Laptop")
	got := <-brought
	pc.expect(got, `"own-work1"`, `"shop.example"`, "seller.example.com", "https://hub.example.com")
	if strings.Contains(got, "secret") {
		t.Error("the token of the hub or the password of the proxy goes along:", got)
	}

	// only a part, and the other one gets it by a link
	call, end = pc.waiting("move", "give", "--only", "connections", "--yes")
	_, all, err := move.Meet(t.Context(), call, "Laptop", nil)
	if got := <-end; err != nil || got.code != 0 || !strings.Contains(string(all), "own-riga1") || strings.Contains(string(all), "shop.example") {
		t.Fatal(err, got, string(all))
	}

	// the person says no
	pc.io.Reads, pc.io.In = true, strings.NewReader("n\n")
	call, end = pc.waiting("move", "give")
	if _, all, err = move.Meet(t.Context(), call, "Stranger", nil); !errors.Is(err, move.ErrRefused) || all != nil {
		t.Fatal(err, string(all))
	}
	if got := <-end; got.code != 1 {
		t.Fatal(got)
	}
	pc.io.Reads, pc.io.In = false, nil

	gone, err := move.Show("Laptop", move.Home(), true)
	if err != nil {
		t.Fatal(err)
	}
	gone.Close()
	pc.expect(pc.run(1, "move", "take", gone.String(), "--yes"), "does not answer")
}

// The window asks through the bridge, and only for its own code somebody has to come in.
func TestTheWindowMeetsInItsOwnName(t *testing.T) {
	if move.Listens(`{"do": "meet"}`) || move.Listens(`{"do": "close"}`) || !move.Listens(`{"do": "show"}`) || move.Listens("") {
		t.Fatal("the firewall opens for nothing")
	}
}
