package desktop

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWidgetSeesAndDoesOnlyItsOwn(t *testing.T) {
	v := opened(t, "https://hub.example.com")
	text := `{"hubs": [{"id": "h1", "url": "https://hub.example.com", "token": "secret", "protocols": {}, "later": 1}], "active": "h1",
		"sites": ["private.example"], "language": "en", "theme": "dark", "big": 12345678901234567}`
	if err := v.store.Write("state", text); err != nil {
		t.Fatal(err)
	}
	if err := v.store.Write("profile-h1", `{"profile": `+strings.Replace(profile, `"servers": [`,
		`"servers": [{"id": "s2", "name": "B", "state": "ready"}, {"id": "s3", "name": "C", "state": "preparing"}, `, 1)+`}`); err != nil {
		t.Fatal(err)
	}
	look := func() (view widgetView) {
		t.Helper()
		got, err := v.handleWidget("look", nil)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(got)
		for _, secret := range []string{"secret", "hub.example.com", "private", "password", "192.0.2.1"} {
			if strings.Contains(string(text), secret) {
				t.Errorf("the widget sees %s: %s", secret, text)
			}
		}
		_ = json.Unmarshal(text, &view)
		return view
	}

	view := look()
	if view.Pause != 15 {
		t.Errorf("a pause of %d minutes", view.Pause)
	}
	if view.Look != "off" || !view.Off || view.Text != "off" || view.City != "" || view.Language != "en" || view.Theme != "dark" || view.Hub != "h1" ||
		len(view.Cities) != 2 || view.Cities[0] != (widgetCity{"s2", "B"}) || view.Cities[1] != (widgetCity{"s1", "A"}) {
		t.Errorf("%+v", view)
	}

	for _, method := range []string{"read", "save", "status", "journal", "connections", "update", "device"} {
		if got, err := v.handleWidget(method, json.RawMessage(`"state"`)); err == nil || got != nil {
			t.Errorf("%s: %v", method, got)
		}
	}
	for _, wrong := range []string{`{"hub": "h2", "city": "s1"}`, `{"hub": "h1", "city": "s3"}`, `{"hub": "h1", "city": "x"}`, `1`} {
		if _, err := v.handleWidget("city", json.RawMessage(wrong)); err == nil {
			t.Error("chosen: ", wrong)
		}
	}
	if _, err := v.handleWidget("city", json.RawMessage(`{"hub": "h1", "city": "s2"}`)); err != nil {
		t.Fatal(err)
	}
	saved, _ := v.store.Read("state")
	if !strings.Contains(saved, `"server":"s2"`) || !strings.Contains(saved, `"later":1`) || !strings.Contains(saved, "12345678901234567") {
		t.Error(saved)
	}
	if view := look(); view.City != "B" || view.Chosen != "s2" {
		t.Errorf("%+v", view)
	}

	was := coreStatus
	defer func() { coreStatus = was }()
	for core, want := range map[string]string{
		`{"health": "checking", "chain": ["VPN", "s1/outline"]}`:                                           "wait connecting B ",
		`{"health": "ok", "chain": ["VPN", "s1/outline"], "beside": "split"}`:                              "on on A outline",
		`{"health": "ok", "chain": ["VPN", "s1/outline"], "beside": "theirs"}`:                             "trouble other_vpn A outline",
		`{"health": "ok", "chain": ["VPN", "s1/outline"], "picking": true}`:                                "trouble picking A outline",
		`{"health": "down", "chain": ["VPN", "s1/outline"], "picking": true, "beside": "both"}`:            "trouble picking B ",
		`{"health": "ok", "chain": ["VPN", "s1/outline"], "picking": true, "beside": "theirs"}`:            "trouble other_vpn A outline",
		`{"health": "down", "chain": ["VPN", "s1/outline"], "listed": true}`:                               "trouble listed B ",
		`{"health": "down", "chain": ["VPN", "s1/outline"], "delays": {"s1/outline": 0}, "listed": false}`: "trouble no_answer B ",
	} {
		coreStatus = func() string { return core }
		v.mu.Lock()
		v.state, v.hubID = on, "h1"
		v.mu.Unlock()
		view := look()
		if got := strings.Join([]string{view.Look, view.Text, view.City, view.Protocol}, " "); got != want {
			t.Errorf("%s: %q, not %q", core, got, want)
		}
	}
	v.mu.Lock()
	v.state, v.paused = off, newPause(time.Minute)
	v.mu.Unlock()
	if view := look(); view.Text != "paused" || view.Until < time.Now().UnixMilli() {
		t.Errorf("%+v", view)
	}
	for own, want := range map[string]int{"90": 90, "1440": 1440, "0": 15, "-5": 15, "1441": 15, "99999999999999": 15} {
		if err := v.store.Write("state", strings.TrimSuffix(text, "}")+`, "pause": `+own+`}`); err != nil {
			t.Fatal(err)
		}
		if view := look(); view.Pause != want || v.offeredPause() != time.Duration(want)*time.Minute {
			t.Errorf("%s: %d", own, view.Pause)
		}
	}
	v.closed.Store(true)
	if view := look(); view.Look != "trouble" || !view.Off || view.Text != "closed" {
		t.Errorf("%+v", view)
	}
	v.closed.Store(false)
}
