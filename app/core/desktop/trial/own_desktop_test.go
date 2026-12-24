//go:build trial && !phone

package trial

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ownFile is a person with a cluster of a study project: its WireGuard file works next to the VPN.
func ownFile(t *testing.T, w *window, server *vpnServer) {
	place := openCluster(t)
	path := filepath.Join(t.TempDir(), "cluster.conf")
	must(t, os.WriteFile(path, []byte(place.file("127.0.0.1")), 0o600))
	defer func() {
		terminal(t, 0, "own", "remove", "Кластер")
		w.until("on", working)
		if strings.Contains(string(w.ask("read", "state")), place.client) {
			t.Error("the key stays")
		}
	}()
	inside := func(what, site string) {
		t.Helper()
		started := time.Now()
		code, address := curl("http://" + site + "/")
		t.Logf("%s: %s %s after %.1f s", what, code, address, time.Since(started).Seconds())
		if code != "200" || address != insideSite {
			t.Error(what, "does not open:", code, address, network())
		}
	}

	if code, _ := curl("http://" + insideSite + "/"); code != "000" {
		t.Fatal("it opens without the file:", code)
	}
	server.forget()
	if out := terminal(t, 0, "import", path, "--name", "Кластер"); !strings.Contains(out, "PostUp") || strings.Contains(out, place.client) {
		t.Error(out)
	}
	w.until("on", working)
	inside("an address", insideSite)
	inside("a name", "node1.cluster.example")
	inside("a name in .local", "node1.trial.local")
	before := server.count("example.com")
	if code, address := curl("https://example.com"); code != "200" || !strings.HasPrefix(address, "198.18.") || server.count("example.com") == before {
		t.Error("the rest must go as usual:", code, address)
	}
	if out := terminal(t, 0, "run", "--yes", "--", "curl", "-4", "-s", "-m", "20", "-o", nowhere, "-w", "%{http_code}", "http://"+insideSite+"/"); strings.TrimSpace(out) != "200" {
		t.Error("a program with the proxy:", out)
	}
	if got := terminalJSON(t, 0); !strings.Contains(fmt.Sprint(got["own"]), "health:ok") {
		t.Error(got["own"])
	}
	startWindow(t)
	shot(t, "8-own-file")

	place.stop()
	for _, site := range []string{insideSite, "node1.cluster.example"} {
		if code, _ := curl("http://" + site + "/"); code != "000" {
			t.Error("open without its server:", site, code)
		}
	}
	if code, _ := curl("https://example.com"); code != "200" {
		t.Error("the rest must work:", code)
	}
	out, end := terminal(t, 0), time.Now().Add(time.Minute) // WireGuard greets a server again after 15 s of silence
	for !strings.Contains(out, "Кластер") && time.Now().Before(end) {
		time.Sleep(3 * time.Second)
		out = terminal(t, 0)
	}
	if !strings.Contains(out, "Кластер") {
		t.Error("nobody says that the server is silent:", out)
	}
	shot(t, "8-own-file-silent")
	killProgram(t)
	if heard := server.heardOf(); len(heard) > 0 {
		t.Error("the server of the hub has heard of the cluster:", heard)
	}
	if strange := place.strange(); len(strange) > 0 {
		t.Error("the DNS server of the file has heard of:", strange)
	}
	if _, err := os.Stat("/tmp/own-file-was-here"); err == nil {
		t.Error("a command of the file was run")
	}
}
