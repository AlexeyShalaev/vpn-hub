package programs

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// List gives the programs of the usual folders.
func List() ([]Program, error) { return listed(folders()), nil }

func folders() []string {
	folders := []string{"/Applications", "/Applications/Utilities", "/System/Applications", "/System/Applications/Utilities"}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, "Applications"))
	}
	return folders
}

// listed finds the installed programs by the path of their folder: one program often consists of several
// ("Google Chrome Helper"), and all of them are inside.
func listed(folders []string) []Program {
	out := []Program{}
	for _, folder := range folders {
		entries, _ := os.ReadDir(folder)
		for _, entry := range entries {
			name, isApp := strings.CutSuffix(entry.Name(), ".app")
			path := filepath.Join(folder, entry.Name())
			if !isApp || strings.ContainsAny(path, ",()") || path == "/Applications/VPN Hub.app" {
				continue
			}
			if real, err := filepath.EvalSymlinks(path); err == nil { // Safari is only a link there
				path = real
			}
			out = append(out, Program{path, name})
		}
	}
	return out
}

// Icon gives the picture of a program as a PNG in base64, or nothing.
func Icon(program string) any {
	if !strings.HasPrefix(program, "/") || !strings.HasSuffix(program, ".app") {
		return nil
	}
	name, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIconFile", "raw", "-o", "-", filepath.Join(program, "Contents/Info.plist")).Output()
	if err != nil {
		return nil
	}
	file := strings.TrimSpace(string(name))
	if filepath.Ext(file) == "" {
		file += ".icns"
	}
	dir, err := os.MkdirTemp("", "vpnhub-icon")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	picture := filepath.Join(dir, "icon.png")
	source := filepath.Join(program, "Contents/Resources", filepath.Base(file))
	if exec.Command("/usr/bin/sips", "-s", "format", "png", "--resampleHeightWidth", "64", "64", source, "--out", picture).Run() != nil {
		return nil
	}
	bytes, err := os.ReadFile(picture)
	if err != nil {
		return nil
	}
	return base64.StdEncoding.EncodeToString(bytes)
}
