//go:build trial && !phone

package trial

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// terminal runs the installed command and gives what it says. There is no terminal here, as in a script.
func terminal(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, more strings.Builder
	command := exec.Command(commandPath, args...)
	command.Stdout, command.Stderr = &out, &more
	err := command.Run()
	code := 0
	if ended := new(exec.ExitError); errors.As(err, &ended) {
		code = ended.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	t.Logf("vpnhub %s → %d\n%s%s", strings.Join(args, " "), code, out.String(), more.String())
	if code != want {
		t.Errorf("vpnhub %v: the exit code is %d, not %d", args, code, want)
	}
	return out.String()
}

func terminalJSON(t *testing.T, want int, args ...string) (out map[string]any) {
	t.Helper()
	if err := json.Unmarshal([]byte(terminal(t, want, append(args, "--json")...)), &out); err != nil {
		t.Error(err)
	}
	return out
}

func cityIn(out map[string]any, name string) string {
	city, _ := out[name].(map[string]any)
	id, _ := city["id"].(string)
	return id
}

// inTheTerminal is a person who works with the command line while the window is open.
func inTheTerminal(t *testing.T, w *window, first *vpnServer, hub *fakeHub, save func(string, any)) {
	const site = "www.python.org"
	if !inPath(t) {
		t.Error("the command is not in the PATH")
	}
	second := &vpnServer{card: first.card}
	address, err := second.open("127.0.0.1:0")
	must(t, err)
	defer second.close()
	_, port, _ := net.SplitHostPort(address)
	hub.more.Store(fmt.Sprintf(`, {"id": "s2", "name": "Варшава", "location": "Польша", "state": "ready", "usage": {"used": 0, "limit": null},
		"connections": [{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "127.0.0.1", "port": %s,
		"cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`, port, password))
	w.ask("refresh", "hub-trial")
	defer func() { // the other parts need the first server
		hub.more.Store("")
		save("active", "hub-trial")
		w.ask("refresh", "hub-trial")
		w.ask("restart", "wait")
		w.ask("start", "wait")
		w.until("on", working)
	}()
	goes := func(what string, visit func() string, firstToo, secondToo bool) {
		t.Helper()
		a, b := first.count(site), second.count(site)
		code := visit()
		if a, b = first.count(site)-a, second.count(site)-b; code != "200" || a > 0 != firstToo || b > 0 != secondToo {
			t.Errorf("%s: %s, %d times through the first server and %d through the second", what, code, a, b)
		}
	}
	plain := func() string {
		code, _ := patiently(t, func() (string, string) { return curl("https://" + site) })
		return code
	}

	terminal(t, 0, "off")
	terminal(t, 3)
	goes("off", plain, false, false)
	terminal(t, 0, "on")
	goes("on", plain, true, false)

	for range 5 { // a program must not get an address of the VPN from the memory of the system
		terminal(t, 0, "pause", "1h")
		goes("paused", plain, false, false)
		terminal(t, 0, "on")
		goes("on after a pause", plain, true, false)
	}
	terminal(t, 0, "pause", "1h")
	goes("paused", plain, false, false)
	if got := terminalJSON(t, 3, "status"); got["pausedUntil"] == nil || got["state"] != "off" {
		t.Error("the pause is not told:", got)
	}
	terminal(t, 0, "on")
	goes("on before the end of the pause", plain, true, false)
	if got := terminalJSON(t, 0, "status"); got["pausedUntil"] != nil {
		t.Error("the pause has not ended:", got)
	}
	terminal(t, 0, "pause")
	terminal(t, 0, "off")
	if got := terminalJSON(t, 3, "status"); got["pausedUntil"] != nil {
		t.Error("the VPN would come back:", got)
	}
	terminal(t, 1, "pause")
	terminal(t, 2, "pause", "5s")
	terminal(t, 0, "on")

	// the window has read the choices before, and changes them after the terminal
	time.Sleep(3 * time.Second) // it still shows the pause, where the label stands higher
	shot(t, "none", direct)
	terminal(t, 0, "city", "varsh")
	goes("another city", plain, false, true)
	terminal(t, 0, "direct", "add", site)
	goes("past the VPN", plain, false, false)
	if got := terminalJSON(t, 0, "check", site); got["way"] != "direct" {
		t.Error(got)
	}
	shot(t, "7-direct-with-the-terminal", banks)
	got := terminalJSON(t, 0, "direct")
	if lists := fmt.Sprint(got["lists"]); lists != "[ru]" || fmt.Sprint(got["sites"]) != "["+site+"]" {
		t.Error("the window and the terminal together:", got)
	}
	// the VPN connects again some seconds after the click
	for started := time.Now(); ; time.Sleep(500 * time.Millisecond) {
		out, err := exec.Command(commandPath, "status", "--json").Output()
		var now map[string]any
		_ = json.Unmarshal(out, &now)
		if err == nil && cityIn(now, "city") == "s2" && cityIn(now, "chosen") == "s2" {
			break
		}
		if time.Since(started) > 20*time.Second {
			t.Errorf("the window has lost the city of the terminal: %v %s", err, out)
			break
		}
	}
	terminal(t, 0, "direct", "remove", site)
	goes("in the VPN again", plain, false, true)
	shot(t, "7-city-of-the-terminal", back)
	if got := terminalJSON(t, 0, "check", site); got["way"] != "vpn" || cityIn(got, "city") != "s2" {
		t.Error(got)
	}

	terminal(t, 0, "city", "auto")
	goes("the automatic choice", plain, true, false)
	terminal(t, 0, "cities")
	compared := terminalJSON(t, 0, "compare", site)
	if cities, _ := compared["cities"].([]any); len(cities) != 2 || cities[0].(map[string]any)["result"] != "opens" || cities[1].(map[string]any)["result"] != "opens" {
		t.Error("through both cities:", compared)
	}
	terminal(t, 0, "check")
	terminal(t, 0, "version")
	if lines := terminalJSON(t, 0, "logs")["lines"].([]any); len(lines) < 5 {
		t.Error(lines)
	}
	terminal(t, 2, "city", "paris")

	save("apps", []string{curlID})
	w.ask("restart", "wait")
	w.until("on", working)
	goes("a program past the VPN", plain, false, false)
	goes("the same one with run", func() string {
		return strings.TrimSpace(terminal(t, 0, "run", "--yes", "--", "curl", "-4", "-s", "-m", "20", "-o", nowhere, "-w", "%{http_code}", "https://"+site))
	}, true, false)
	terminal(t, 37, "run", "curl", "-s", "-o", nowhere, "file:///no-such-file") // what the program says comes through
	save("apps", []string{})

	// the hub takes this computer once more, by the link of the panel
	connected := terminalJSON(t, 0, "connect", hub.URL+"/pair#ABCD2345", "--yes")
	if cities, _ := connected["cities"].([]any); len(cities) != 2 {
		t.Error(connected)
	}
	if text := string(w.ask("read", "state")); strings.Contains(text, "hub-trial") || !strings.Contains(text, "token-of-the-invitation") {
		t.Error("the new connection does not replace the old one:", text)
	}
	terminal(t, 0, "on")
	goes("connected by the terminal", plain, true, false)
	forAnAssistant(t, w)
	if words := completed(t, "city ams"); words != nil && !slices.Contains(words, "amsterdam") {
		t.Error("the completion:", words)
	}
}

// forAnAssistant is what a program with AI and the window do with the command that is installed.
func forAnAssistant(t *testing.T, w *window) {
	t.Helper()
	inWindow := func(in string, args ...string) (out map[string]any) {
		if err := json.Unmarshal(w.ask("terminal", map[string]any{"args": args, "in": in, "language": "en"}), &out); err != nil {
			t.Error(args, err)
		}
		return out
	}
	path, _ := inWindow("", "assistants")["command"].(string)
	server := exec.Command(path, "mcp", "--read-only")
	in, err := server.StdinPipe()
	must(t, err)
	out, err := server.StdoutPipe()
	must(t, err)
	must(t, server.Start())
	fmt.Fprintln(in, `{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "trial", "version": "1"}}}`)
	fmt.Fprintln(in, `{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": "snapshot", "arguments": {}}}`)
	answers := bufio.NewReader(out)
	for range 2 {
		if line, err := answers.ReadString('\n'); err != nil || !strings.Contains(line, `"result"`) || strings.Contains(line, `"isError":true`) || strings.Contains(line, password) {
			t.Error("the MCP server:", line, err)
		}
	}
	must(t, in.Close())
	must(t, server.Wait())

	const answer = "I would do this:\n```\ndirect add assistant.example\n```\n"
	if got := inWindow(answer, "plan", "-"); fmt.Sprint(got["commands"]) != "[map[changes:true command:direct add assistant.example]]" {
		t.Error(got)
	}
	if got := inWindow(answer, "apply", "-", "--yes"); got["applied"] != true {
		t.Error(got)
	}
	if text := terminal(t, 0, "why", "assistant.example"); !strings.Contains(text, "assistant.example") || strings.Contains(text, "no rule") {
		t.Error(text)
	}
	if got := inWindow("", "undo"); got["undone"] == nil {
		t.Error(got)
	}
}
