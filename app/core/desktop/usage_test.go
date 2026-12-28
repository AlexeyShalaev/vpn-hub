package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The permission works at once, also while the VPN is off.
func TestTheWindowAsksWhatTakesTheTraffic(t *testing.T) {
	v := opened(t, "https://hub.example.com")
	call := func(method string, args any) string {
		t.Helper()
		text, _ := json.Marshal(args)
		answer, err := v.Handle(method, text)
		if err != nil {
			t.Fatal(method, err)
		}
		return fmt.Sprint(answer)
	}
	choose := func(usage bool) {
		t.Helper()
		text := fmt.Sprintf(`{"hubs": [{"id": "h1", "url": "https://hub.example.com"}], "active": "h1", "usage": %t, "services": {"steam": "direct"}}`, usage)
		if err := v.store.Write("state", text); err != nil {
			t.Fatal(err)
		}
		call("guard", nil)
	}
	if err := v.store.Write("profile-h1", `{"profile": {"servers": []}}`); err != nil {
		t.Fatal(err)
	}
	p, err := v.store.Plan()
	if err != nil || !strings.Contains(p.Settings, `"usage":false`) {
		t.Fatal(p.Settings, err)
	}
	file := filepath.Join(v.home, "usage.json")
	if err := os.MkdirAll(v.home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"`+time.Now().Format(time.DateOnly)+`": {"steam": {"vpn": 41}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	choose(true)
	if p, _ := v.store.Plan(); !strings.Contains(p.Settings, `"services":{"steam":"direct"}`) || !strings.Contains(p.Settings, `"usage":true`) {
		t.Error(p.Settings)
	}
	if got := call("used", 30); !strings.Contains(got, `"id":"steam","kind":"games","name":"Steam","vpn":41`) {
		t.Error(got)
	}
	if got := call("openedPast", nil); got != "{}" {
		t.Error(got)
	}
	choose(false)
	if _, err := os.Stat(file); err == nil {
		t.Error("the person does not want it, and the file stays")
	}
	choose(true)
	call("forgetUsed", nil)
	if got := call("used", 30); !strings.Contains(got, `"items":[]`) {
		t.Error(got)
	}
	choose(false)
}
