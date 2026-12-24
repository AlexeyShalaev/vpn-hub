package desktop

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func asPerson(method string, args json.RawMessage) (any, bool, error) {
	text := ""
	_ = json.Unmarshal(args, &text)
	switch method {
	case "apps":
		return programs(programFolders()), true, nil
	case "icon":
		return icon(text), true, nil
	case "uninstall":
		return nil, true, asAdministrator("uninstall")
	case "open":
		return nil, true, asAdministrator("open")
	case "url":
		return nil, true, openURL(text)
	}
	return nil, false, nil
}

func openURL(text string) error {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" {
		return errors.New("not a web page")
	}
	return exec.Command("/usr/bin/open", u.String()).Run()
}

// asAdministrator asks for the password and removes the app, or opens the internet when the service does not answer.
func asAdministrator(what string) error {
	command := "/Library/PrivilegedHelperTools/vpn-hub-service " + what
	return exec.Command("/usr/bin/osascript", "-e", `do shell script "`+command+`" with administrator privileges`).Run()
}

func programFolders() []string {
	folders := []string{"/Applications", "/Applications/Utilities", "/System/Applications", "/System/Applications/Utilities"}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, "Applications"))
	}
	return folders
}

// programs lists the installed programs by the path of their folder: one program often consists of several
// ("Google Chrome Helper"), and all of them are inside.
func programs(folders []string) []map[string]string {
	out := []map[string]string{}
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
			out = append(out, map[string]string{"id": path, "name": name})
		}
	}
	return out
}

// icon gives the picture of a program as a PNG in base64, or nothing.
func icon(program string) any {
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
