package desktop

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

func TestGuestsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	starts := pc.core.starts
	pc.expect(pc.run(0, "guests"), "off")
	pc.run(1, "guests", "password")
	pc.core.guests = map[string]any{"state": "open", "at": "192.168.1.5", "came": []map[string]any{
		{"card": "02:00:00:00:00:07", "at": "192.168.1.35", "in": false}, {"card": "", "at": "192.168.1.36", "in": false},
	}}
	shown := pc.run(0, "guests", "on")
	pc.expect(shown, "192.168.1.5", "11090", "vpnhub guests let 192.168.1.35")
	password := pc.saved()["guests"].(map[string]any)["password"].(string)
	if !regexp.MustCompile(`^[a-z2-9]{10}$`).MatchString(password) || strings.Contains(shown+pc.run(0, "guests", "--json")+pc.run(0, "settings"), password) {
		t.Error("the password:", password, shown)
	}
	if got := pc.run(0, "guests", "password"); got != password+"\n" {
		t.Error(got)
	}
	if pc.letIn != 1 {
		t.Error("the firewall was opened:", pc.letIn)
	}

	pc.run(1, "guests", "let", "192.168.1.99")
	pc.expect(pc.run(1, "guests", "let", "192.168.1.36"), "password")
	pc.expect(pc.run(0, "guests", "let", "192.168.1.35", "Play", "Station"), "Without a password: Play Station", "Uses it now: Play Station")
	pc.run(0, "guests", "let", "192.168.1.35", "PS5")
	var plan hub.Plan
	plan, err := pc.v.store.Plan()
	if err != nil || strings.Count(plan.Settings, "02:00:00:00:00:07") != 1 || !strings.Contains(plan.Settings, `"port":11090`) {
		t.Error("the core gets:", plan.Settings, err)
	}
	pc.run(1, "guests", "forget", "Xbox")
	pc.run(0, "guests", "forget", "ps5")
	if got := pc.saved()["guests"].(map[string]any)["devices"].([]any); len(got) != 0 {
		t.Error(got)
	}
	pc.run(0, "guests", "new-password")
	if pc.saved()["guests"].(map[string]any)["password"] == password {
		t.Error("the password is the same")
	}
	pc.core.guests = map[string]any{"state": "elsewhere", "at": "192.168.7.5", "came": []any{}}
	pc.expect(pc.run(0, "guests"), "vpnhub guests here")
	pc.run(0, "guests", "here")
	pc.core.guests = map[string]any{"state": "busy"}
	pc.expect(pc.run(0, "guests"), "guests-port 11091")
	pc.run(2, "guests", "sideways")
	pc.run(2, "guests", "let")
	pc.run(0, "guests", "off")
	if pc.core.starts != starts {
		t.Error("the VPN starts again because of a guest, and breaks what is open")
	}
	file := pc.run(0, "backup", "save", "-")
	if strings.Contains(file, `"guests"`) {
		t.Error("the file with settings has the password:", file)
	}
}
