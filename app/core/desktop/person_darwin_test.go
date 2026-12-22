package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProgramsOfAMac(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Firefox.app", "Bad, name.app", "Folder"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := programs([]string{dir, "/no/such/folder"})
	if len(got) != 1 || got[0]["name"] != "Firefox" || filepath.Base(got[0]["id"]) != "Firefox.app" {
		t.Error(got)
	}
	if text, _ := icon("/System/Applications/Calculator.app").(string); len(text) < 1000 {
		t.Error("no icon:", len(text))
	}
	if icon("/etc/passwd") != nil || icon("../x.app") != nil {
		t.Error("not a program")
	}
}
