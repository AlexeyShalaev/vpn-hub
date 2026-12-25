//go:build trial

package trial

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// helpWith is a request for help in the profile. The answer is null or an object.
func helpWith(answer string) string {
	return fmt.Sprintf(`{"at": %d, "kind": "nothing", "text": "", "closed": false, "answer": %s}`, time.Now().Unix(), answer)
}

// answerHelp is what the owner writes: a few words and a city that the app offers as a button.
func answerHelp(hub *fakeHub, city string) {
	hub.heard.Store(false)
	hub.help.Store(helpWith(fmt.Sprintf(`{"text": "Возьми другой город", "at": %d, "do": {"do": "city", "server": %q}}`, time.Now().Unix(), city)))
}

// lookAtRequest waits for the request and checks that the hub hears what it needs and nothing else: the first server is
// silent, the second one answers.
func lookAtRequest(t *testing.T, hub *fakeHub, secrets ...string) {
	t.Helper()
	text := ""
	for started := time.Now(); text == ""; time.Sleep(300 * time.Millisecond) {
		if text, _ = hub.asked.Load().(string); time.Since(started) > 20*time.Second {
			t.Fatal("the hub has got no request")
		}
	}
	t.Log("asked: ", text)
	var got struct {
		Kind, Text string
		Seen       map[string]any
	}
	must(t, json.Unmarshal([]byte(text), &got))
	if got.Kind != "nothing" || got.Text != "" || got.Seen["found"] != "city" || got.Seen["vpn"] != "on" || got.Seen["city"] != "s1" {
		t.Errorf("not what the person sees: %+v", got)
	}
	servers, _ := json.Marshal(got.Seen["servers"])
	if s := string(servers); !strings.Contains(s, `"s2":{"outline":"ok"}`) || strings.Contains(s, `"s1":{"outline":"ok"}`) {
		t.Error("the servers: ", s)
	}
	for name := range got.Seen {
		if !slices.Contains([]string{"found", "vpn", "city", "servers", "update"}, name) {
			t.Error("the hub hears more than it should: ", name)
		}
	}
	for _, secret := range append(secrets, password, "token", "http", "python") {
		if strings.Contains(text, secret) {
			t.Error("in the request: ", secret)
		}
	}
}
