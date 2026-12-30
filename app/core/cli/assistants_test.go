package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// onPaper is a computer with a home folder that belongs only to the test.
func onPaper(t *testing.T, on string) (home string, run func(want int, args ...string) string) {
	t.Helper()
	home = t.TempDir()
	wasHome, was := Home, system
	t.Cleanup(func() { Home, system = wasHome, was })
	Home, system = func() (string, error) { return home, nil }, on
	env := map[string]string{"APPDATA": filepath.Join(home, "Roaming"), "LOCALAPPDATA": filepath.Join(home, "Local")}
	return home, func(want int, args ...string) string {
		t.Helper()
		var out strings.Builder
		code := Run(append([]string{"assistants"}, args...), "1.2.3", IO{In: strings.NewReader(""), Out: &out, Err: &out, Env: func(name string) string { return env[name] }})
		if code != want {
			t.Errorf("%s: %d, not %d: %s", args, code, want, out.String())
		}
		return out.String()
	}
}

func write(t *testing.T, text string, path ...string) string {
	t.Helper()
	file := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func read(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func entryIn(t *testing.T, file string) map[string]any {
	t.Helper()
	var all struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(read(t, file)), &all); err != nil {
		t.Fatal(err)
	}
	return all.Servers["vpnhub"]
}

func TestAProgramIsConnectedAndLeftAsItWas(t *testing.T) {
	home, run := onPaper(t, "linux")
	const mine = "{\n  \"zeta\": 1.50,\n  \"mcpServers\": {\n    \"own\": {\n      \"command\": \"x\",\n      \"env\": {\n        \"KEY\": \"<&>\"\n      }\n    }\n  },\n  \"alpha\": true\n}\n"
	file := write(t, mine, home, ".lmstudio", "mcp.json")
	if text := run(0); !strings.Contains(text, "lmstudio\tnot connected") || strings.Contains(text, "Jan") {
		t.Error(text)
	}
	run(0, "connect", "LM Studio")
	one := entryIn(t, file)
	if command, _ := one["command"].(string); !strings.Contains(command, "vpnhub") || len(one["args"].([]any)) != 1 {
		t.Error(one)
	}
	text := read(t, file)
	if strings.Index(text, "zeta") > strings.Index(text, "own") || strings.Index(text, "own") > strings.Index(text, "alpha") || !strings.Contains(text, `"zeta": 1.50`) || !strings.Contains(text, `"<&>"`) {
		t.Error("what was there has changed:", text)
	}
	if read(t, file+".before-vpnhub") != mine {
		t.Error("the former file is not kept")
	}
	run(0, "connect", "lmstudio", "--read-only")
	if args := entryIn(t, file)["args"].([]any); len(args) != 2 {
		t.Error("connected twice:", args)
	}
	if text := run(0); !strings.Contains(text, "can only look") {
		t.Error(text)
	}
	var seen struct {
		Programs []assistantJSON
		Command  string
	}
	if err := json.Unmarshal([]byte(run(0, "--json")), &seen); err != nil || len(seen.Programs) != 1 || seen.Command == "" || !seen.Programs[0].Connected || !seen.Programs[0].ReadOnly {
		t.Error(seen, err)
	}
	run(0, "disconnect", "lmstudio")
	if read(t, file) != mine {
		t.Error("not as before:", read(t, file))
	}
	run(0, "disconnect", "lmstudio")
	if left, _ := filepath.Glob(filepath.Join(home, ".lmstudio", "*")); len(left) != 2 {
		t.Error(left)
	}
}

func TestAProgramWithoutAFile(t *testing.T) {
	home, run := onPaper(t, "linux")
	for _, empty := range []string{"-", "", "  \n", "{}", `{"mcpServers": null}`, "\ufeff{}"} {
		file := filepath.Join(home, ".cursor", "mcp.json")
		if write(t, empty, file); empty == "-" {
			_ = os.Remove(file)
		}
		run(0, "connect", "cursor")
		if one := entryIn(t, file); one["type"] != "stdio" {
			t.Errorf("%q: %v", empty, one)
		}
	}
}

func TestAFileThatIsNotPlainStays(t *testing.T) {
	home, run := onPaper(t, "linux")
	for _, strange := range []string{"{\n // mine\n \"mcpServers\": {}}", `{"mcpServers": {}`, `{"mcpServers": []}`, `[]`, `{} {}`} {
		file := write(t, strange, home, ".cursor", "mcp.json")
		if text := run(1, "connect", "cursor"); !strings.Contains(text, "mcpServers yourself") {
			t.Error(text)
		}
		if read(t, file) != strange {
			t.Errorf("changed: %q", strange)
		}
	}
}

func TestWhereProgramsKeepTheirServers(t *testing.T) {
	for on, files := range map[string]map[string]string{
		"windows": {"claude": "Roaming/Claude/claude_desktop_config.json", "jan": "Roaming/Jan/data/mcp_config.json"},
		"darwin":  {"claude": "Library/Application Support/Claude/claude_desktop_config.json", "jan": "Library/Application Support/Jan/data/mcp_config.json"},
		"linux":   {"claude": ".config/Claude/claude_desktop_config.json", "jan": ".local/share/Jan/data/mcp_config.json"},
	} {
		t.Run(on, func(t *testing.T) {
			home, run := onPaper(t, on)
			if text := run(1, "connect", "claude"); !strings.Contains(text, "not found") {
				t.Error(text)
			}
			for id, name := range files {
				file := write(t, "{}", home, filepath.FromSlash(name))
				if text := run(0, "connect", id); !strings.Contains(text, "open it again") {
					t.Error(text)
				}
				if entryIn(t, file) == nil {
					t.Error(read(t, file))
				}
			}
			if on != "windows" {
				return
			}
			store := write(t, "{}", home, "Local", "Packages", "Claude_abc", "LocalCache", "Roaming", "Claude", "claude_desktop_config.json")
			run(0, "connect", "claude")
			if entryIn(t, store) == nil {
				t.Error("the one from the store was not connected")
			}
		})
	}
}

func TestWrongWordsAboutAssistants(t *testing.T) {
	_, run := onPaper(t, "linux")
	run(2, "connect")
	run(2, "connect", "notepad")
	run(2, "join", "jan")
	run(0)
}

func TestTheAnswerOfAChat(t *testing.T) {
	for text, want := range map[string]string{
		"need youtube auto\ncity auto": "need youtube auto\ncity auto",
		"Do this:\n```bash\nneed youtube auto\n```\nand then\n```\ncity auto\n```\nGood luck": "need youtube auto\n\ncity auto\n\n",
	} {
		if got := inBlocks(text); got != want {
			t.Errorf("%q", got)
		}
	}
}
