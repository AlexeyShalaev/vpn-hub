package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProgramsOfTheMenu(t *testing.T) {
	dir := t.TempDir()
	binary, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, text string, mode os.FileMode) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	browser := put("browser/bin/browser", string(binary[:64]), 0o755)
	image := put("pictures/One.AppImage", string(binary[:64]), 0o755)
	picture := put("icon.png", "\x89PNG picture", 0o644)
	entry := func(name, text string) {
		put("menu/"+name+".desktop", "[Desktop Entry]\nType=Application\n"+text, 0o644)
	}
	entry("a", "Name=Browser\nName[ru]=Браузер\nIcon="+picture+"\nExec=env A=1 "+browser+" %u\n[Desktop Action new]\nName=New window\nExec=/bin/true\n")
	entry("b", "Name=Tool\nExec=/usr/bin/env\n")
	entry("c", "Name=Hidden\nNoDisplay=true\nExec=/usr/bin/tar\n")
	entry("d", "Name=Image\nExec="+image+"\n")
	entry("e", "Name=Archive\nExec=tar\n")
	entry("f", "Name=Sandbox\nExec=/bin/sh -c x\n")
	entry("0", "Name=Mail in the browser\nExec="+browser+" --app-id=mail\n")
	entry("g", "Name=Script\nExec="+put("script/run", "#!/bin/sh\n", 0o755)+"\n")
	entry("h", "Name=Snake\nExec="+put("snake/python3.12", string(binary[:64]), 0o755)+" game.py\n")
	entry("i", "Name=Maps\nExec="+put("maps/gapplication", string(binary[:64]), 0o755)+" launch org.gnome.Maps\n")
	t.Setenv("LANG", "ru_RU.UTF-8")

	got := programs([]string{filepath.Join(dir, "menu"), "/no/such/folder"})
	if len(got) != 2 || got[0]["name"] != "Браузер" || got[0]["id"] != filepath.Join(dir, "browser")+"/" || got[1]["id"] != "/usr/bin/tar" {
		t.Error(got)
	}
	if text, _ := icon(got[0]["id"]).(string); text == "" {
		t.Error("no icon")
	}
	if icon("/etc/passwd") != nil {
		t.Error("not a program")
	}
}

func TestWhoMayUseTheSwitch(t *testing.T) {
	for uid, want := range map[uint32]bool{0: true, 1000: true, 33: false, 999: false, 60001: true, 61184: false, 65534: false, 1200000001: true} {
		if uint32(os.Geteuid()) != uid && isPerson(uid) != want {
			t.Error(uid)
		}
	}
}
