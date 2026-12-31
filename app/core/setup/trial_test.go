//go:build trial

package setup

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A real new server gets a hub and a VPN, see .github/workflows/app-setup.yml. Only the certificates come from Pebble, the
// server that the authors of Let's Encrypt test with: SERVER is an address that nobody on the internet can reach.
func TestTrial(t *testing.T) {
	at, first, fresh := os.Getenv("SERVER"), os.Getenv("PASSWORD"), "Second&password(2"
	root, err := os.ReadFile(os.Getenv("ROOT")) // of the certificates
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile(os.Getenv("MINICA")) // of Pebble itself
	if err != nil {
		t.Fatal(err)
	}
	trusted := x509.NewCertPool()
	trusted.AppendCertsFromPEM(root)
	client := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: trusted}}}
	opens = func(_ context.Context, url string) bool {
		answer, err := client.Get(url)
		if err != nil {
			t.Log(err)
			return false
		}
		_ = answer.Body.Close()
		return answer.StatusCode == http.StatusOK
	}
	more = []string{
		"cat >minica.pem <<'PEM'", strings.TrimSpace(string(theirs)), "PEM",
		"cat >root.pem <<'PEM'", strings.TrimSpace(string(root)), "PEM",
		"cat /etc/ssl/certs/ca-certificates.crt root.pem >all.pem",
		`sed -i -e 's|^    image: caddy:2.*|&\n    extra_hosts: ["pebble:10.77.0.1"]|' -e 's|^      VPNHUB_DOMAIN: .*|&\n      SSL_CERT_FILE: /pebble.pem|' -e 's|^    volumes:$|&\n      - /var/lib/vpnhub-setup/minica.pem:/pebble.pem:ro|' caddy.compose.yaml`,
		"export VPNHUB_ANY_IP=1 VPNHUB_ACME_CA=https://pebble:14000/dir CURL_CA_BUNDLE=$here/all.pem",
	}

	access := map[string]any{"host": at, "user": os.Getenv("LOGIN"), "password": first}
	look := map[string]any{"do": "look", "access": access}
	looked := asked(t, look)
	if os.Getenv("EXPIRED") != "" {
		if looked.Trouble == nil || looked.Trouble.ID != "password_expired" {
			t.Fatalf("%+v", looked.Trouble)
		}
		if got := asked(t, map[string]any{"do": "renew", "access": access, "fresh": fresh}); got.Trouble != nil {
			t.Fatal(got.Trouble)
		}
		access["password"] = fresh
		looked = asked(t, look)
	}
	if looked.Trouble != nil {
		t.Fatal(looked.Trouble)
	}
	for _, one := range looked.Findings {
		t.Logf("%-12s %-4s %s. %s", one.ID, one.Level, one.Title.En, one.Text.En)
	}
	if got := levels(looked.Findings); got != "memory:fix docker:fix" || !looked.Ready {
		t.Errorf("found %s", got)
	}
	access["fingerprint"] = looked.Fingerprint

	// the hosting company has closed port 80
	closed := []string{"iptables", "-I", "OUTPUT", "-d", at, "-p", "tcp", "--dport", "80", "-j", "REJECT"}
	if out, err := exec.Command("sudo", closed...).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	wish := map[string]any{"phone": "+12025550123", "password": "p4ss$word`id`", "language": "en"}
	start := map[string]any{"do": "start", "access": access, "wish": wish}
	got := carried(t, start, access)
	if got.Trouble == nil || got.Trouble.ID != "port80" || got.Done {
		t.Fatalf("%+v\n%s", got.Trouble, got.Log)
	}

	// and has opened it again
	closed[1] = "-D"
	if out, err := exec.Command("sudo", closed...).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	if found := asked(t, look); !found.Begun || found.Hub != "" {
		t.Errorf("%+v", found.Look)
	}
	if os.Getenv("EXPIRED") == "" { // both ways lead on
		start = map[string]any{"do": "again", "access": access}
	}
	if got = carried(t, start, access); !got.Done || got.Key == "" || got.URL != "https://"+at+":8443" {
		t.Fatalf("%+v\n%s", got.Trouble, got.Log)
	}
	if found := asked(t, look); found.Ready || found.Begun || found.Hub != got.URL {
		t.Errorf("%+v", found.Look)
	}
	var a Access
	text, _ := json.Marshal(access)
	_ = json.Unmarshal(text, &a)
	l, err := held.take(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	if said, err := l.script(t.Context(), `cd /var/lib/vpnhub-setup; ls; docker inspect $(docker ps -aq) | grep -c p4ss; grep -rlF 'p4ss' . /root/vpn-hub; :`); err != nil || !strings.HasSuffix(said, "\n0\n") {
		t.Errorf("the password of the panel is still there: %s %v", said, err)
	}

	call := func(method, path, token string, body any) map[string]any {
		t.Helper()
		text, _ := json.Marshal(body)
		ask, _ := http.NewRequest(method, got.URL+path, bytes.NewReader(text))
		ask.Header.Set("Content-Type", "application/json")
		ask.Header.Set("X-Requested-With", "trial")
		ask.Header.Set("Authorization", "Bearer "+token)
		answer, err := client.Do(ask)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		said, _ := io.ReadAll(answer.Body)
		out := map[string]any{}
		if json.Unmarshal(said, &out); answer.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, answer.StatusCode, said)
		}
		return out
	}
	device := call("POST", "/api/v1/client/login", "", map[string]any{"phone": wish["phone"], "password": wish["password"], "platform": "windows", "name": "Trial"})
	var profile string
	for until := time.Now().Add(3 * time.Minute); time.Now().Before(until); time.Sleep(3 * time.Second) {
		text, _ := json.Marshal(call("GET", "/api/v1/client/profile", fmt.Sprint(device["token"]), nil)["servers"])
		if profile = string(text); strings.Contains(profile, `"xray"`) && strings.Contains(profile, `"awg"`) && !strings.Contains(profile, `"preparing"`) {
			break
		}
	}
	if !strings.Contains(profile, `"ready"`) || strings.Contains(profile, `"preparing"`) || strings.Contains(profile, `"unavailable"`) {
		t.Errorf("the device has no VPN: %.600s", profile)
	}
	if !answers(t.Context(), at+":443") {
		t.Error("Xray does not answer")
	}
	if os.Getenv("MOVE") == "" {
		return
	}

	// the hub is lost and comes back from a copy; the VPN on the server does not notice
	jar, _ := cookiejar.New(nil)
	client.Jar = jar
	call("POST", "/api/v1/auth/login", "", map[string]any{"phone": wish["phone"], "password": wish["password"]})
	file, err := client.Get(got.URL + "/api/v1/admin/system/backups/" + url.PathEscape(fmt.Sprint(call("POST", "/api/v1/admin/system/backups", "", map[string]any{})["id"])) + "/download")
	if err != nil {
		t.Fatal(err)
	}
	copied, _ := io.ReadAll(file.Body)
	_ = file.Body.Close()
	before := got
	if _, err := l.script(t.Context(), "cd /root/vpn-hub && docker compose down -v && cd / && rm -rf /root/vpn-hub /var/lib/vpnhub-setup"); err != nil {
		t.Fatal(err)
	}
	move := func() {
		t.Helper()
		if looked, err := Move(t.Context(), a, Wish{Language: "en"}, Copy{Data: copied, Master: before.Key}); err != nil || !looked.Started {
			t.Fatalf("%+v %v", looked, err)
		}
	}
	move()
	time.Sleep(40 * time.Second) // in the middle of it the person thinks better of it
	if err := Drop(t.Context(), a, before.Key); err != nil {
		t.Fatal(err)
	}
	if found := asked(t, look); !found.Ready || found.Begun || found.Hub != "" {
		t.Errorf("something is left: %+v", found.Look)
	}
	move()
	if got = watched(t, access); !got.Done || got.Key != before.Key || got.URL != before.URL {
		t.Fatalf("%+v\n%s", got.Trouble, got.Log)
	}
	if err := Drop(t.Context(), a, before.Key); id(err) != "moved_already" {
		t.Errorf("a hub that works is taken away: %v", err)
	}
	if text, _ := json.Marshal(call("GET", "/api/v1/client/profile", fmt.Sprint(device["token"]), nil)["servers"]); !strings.Contains(string(text), `"ready"`) {
		t.Errorf("the device does not find its servers: %.600s", text)
	}
	jar, _ = cookiejar.New(nil)
	client.Jar = jar
	call("POST", "/api/v1/auth/login", "", map[string]any{"phone": wish["phone"], "password": wish["password"]})
	if said, err := l.script(t.Context(), `ls /var/lib/vpnhub-setup; docker inspect $(docker ps -aq) | grep -c 'Aa1[0-9a-f]\|[+]10000000000'; :`); err != nil || !strings.HasSuffix(said, "\n0\n") || strings.Contains(said, "copy\n") {
		t.Errorf("something is left of the move: %s %v", said, err)
	}
}

// carried starts the work and waits for its end.
func carried(t *testing.T, start, access map[string]any) State {
	t.Helper()
	if got := asked(t, start); got.Trouble != nil || start["do"] == "start" && !got.Started {
		t.Fatalf("%+v %+v", got.Trouble, got.Look)
	}
	return watched(t, access)
}

func watched(t *testing.T, access map[string]any) State {
	t.Helper()
	begun, shown := time.Now(), ""
	for time.Since(begun) < 25*time.Minute {
		got := asked(t, map[string]any{"do": "state", "access": access})
		now := ""
		for _, one := range got.Steps {
			now += " " + one.ID + ":" + one.State
			if one.State == "fail" {
				now += " (" + one.Text.En + ")"
			}
		}
		if now != shown {
			t.Logf("%4.0f s %s", time.Since(begun).Seconds(), now)
			shown = now
		}
		if !got.Running {
			got.State.Trouble = got.Trouble
			return got.State
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("no end")
	return State{}
}
