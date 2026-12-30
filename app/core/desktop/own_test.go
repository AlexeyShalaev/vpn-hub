package desktop

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const keyOfAFile = "QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUE="

func fileFor(network string) string {
	return "[Interface]\nPrivateKey = " + keyOfAFile + "\nAddress = 10.8.0.2/24\nPostUp = reboot\n[Peer]\nPublicKey = " + keyOfAFile +
		"\nEndpoint = 192.0.2.7:51820\nAllowedIPs = " + network + "\n"
}

func TestOwnFilesFromATerminal(t *testing.T) {
	pc := newComputer(t)
	answer := `{"ms": 30}`
	usual := probeOwn
	probeOwn = func(string) string { return answer }
	t.Cleanup(func() { probeOwn = usual })
	run := func(want int, args ...string) string {
		t.Helper()
		out := pc.run(want, args...)
		if strings.Contains(out, keyOfAFile) {
			t.Error("the key is printed")
		}
		return out
	}
	dir := t.TempDir()
	put := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cluster, lab := put("cluster.conf", fileFor("10.66.0.0/24")), put("lab.conf", fileFor("10.66.0.0/16"))
	pc.expect(run(0, "own"), "")
	pc.expect(run(0, "import", cluster), "cluster: on", "10.66.0.0/24", "The server answers", "The VPN is off", "Left out", "PostUp")
	pc.run(0, "on")
	if got := pc.core.settings.Own; len(got) != 1 || !got[0].On || got[0].Core["private-key"] != keyOfAFile {
		t.Fatal("the running VPN has:", got)
	}
	pc.expect(run(1, "import", cluster), "there is “cluster” already", "--name")
	pc.expect(run(0, "import", lab, "--name", "Моя работа"), "added, but it is off", "10.66.0.0/24 already goes through cluster", `vpnhub own on "Моя работа"`)
	pc.expect(run(1, "own", "on", "моя", "работа"), "already goes through cluster", "--yes")
	answer = `{"error": "connect"}`
	pc.expect(run(0, "own", "on", "--yes", "Моя", "работа"), "cluster: off", "Моя работа: on", "does not answer")
	if got := pc.core.settings.Own; got[0].On || !got[1].On {
		t.Error("the running VPN has:", got)
	}
	pc.expect(run(0, "own"), "cluster\toff\t10.66.0.0/24\n", "Моя работа\ton\t10.66.0.0/16\n")
	pc.expect(run(0, "own", "names", "моя", "*.Cluster.local", "lab.example"), "cluster.local\nlab.example\n")
	if got := pc.core.settings.Own[1].Names; len(got) != 2 {
		t.Error("the running VPN has:", got)
	}
	run(2, "own", "names", "моя", "com")

	pc.core.ownDown = pc.core.settings.Own[1].ID
	pc.expect(run(0), "The VPN is on", "Моя работа: the server does not answer", "the rest works")
	if got := pc.json(0)["own"].([]any); len(got) != 2 || got[1].(map[string]any)["health"] != "down" || got[0].(map[string]any)["health"] != nil {
		t.Error(got)
	}
	run(0, "own", "--json")

	home := put("home.conf", fileFor("0.0.0.0/0"))
	pc.expect(run(0, "import", home, "--name", "Дача"), "one more city", "vpnhub city Дача")
	pc.expect(run(0, "cities"), "Дача", "your own connection")
	pc.expect(run(0, "city", "dacha"), "Дача")
	server := pc.core.settings.Server
	if !strings.HasPrefix(server, "own-") {
		t.Error(server)
	}
	if got := pc.json(0); got["through"] != nil {
		t.Error(got)
	}
	pc.core.first = "s2/outline"
	pc.expect(run(0), "Дача, 45 ms, through another server: Варшава")
	if got := pc.json(0); got["through"].(map[string]any)["id"] != "s2" || got["city"].(map[string]any)["id"] != server {
		t.Error(got)
	}
	pc.core.silent = true
	pc.expect(run(3), "The other server that it goes through does not answer")
	pc.core.silent, pc.core.first = false, ""
	pc.expect(run(0, "own", "remove", "Дача"), "removed with its keys")
	if pc.core.settings.Server != "" || strings.Contains(pc.state(), server) {
		t.Error("the city is gone, but it is chosen:", pc.state())
	}
	pc.expect(run(0, "own", "off", "моя"), "off")
	pc.expect(run(0, "own", "remove", "cluster"), "removed")
	pc.expect(run(0, "own", "remove", "моя"), "removed")
	pc.expect(pc.state(), `"own":[]`, `"future":{"kept":1.50}`)
	if strings.Contains(pc.state(), keyOfAFile) {
		t.Error("the keys stay")
	}

	pc.io.Language = "ru"
	pc.expect(run(1, "import", put("bad.conf", fileFor("10.0.0.0/8")+"[Peer]\n")), "несколько серверов")
	pc.expect(run(1, "import", filepath.Join(dir, "none.conf")), "не получилось открыть")
	pc.io.In = strings.NewReader(fileFor("10.1.0.0/16"))
	run(2, "import", "-")
	pc.io.In = strings.NewReader(fileFor("10.1.0.0/16"))
	pc.expect(run(0, "import", "-", "--name", "Стенд"), "Стенд: включён")
	run(2, "import")
	run(2, "own", "rename", "x")
	run(2, "own", "off", "nothing")
}

func TestHomeNetworks(t *testing.T) {
	addresses, _ := net.InterfaceAddrs()
	networks := homeNetworks()
	for _, text := range networks {
		network := netip.MustParsePrefix(text)
		if network.Addr().IsLoopback() {
			t.Error(text)
		}
	}
	t.Log(networks, addresses)
}
