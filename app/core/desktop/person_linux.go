package desktop

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var icons sync.Map // id of a program → file of its picture

func asPerson(method string, args json.RawMessage) (any, bool, error) {
	text := ""
	_ = json.Unmarshal(args, &text)
	switch method {
	case "apps":
		return programs(menuFolders()), true, nil
	case "icon":
		return icon(text), true, nil
	case "open": // the service does not answer, an administrator can open the internet without it
		return nil, true, exec.Command("pkexec", "/opt/vpn-hub/vpnhub-service", "open").Run()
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
	return exec.Command("xdg-open", u.String()).Run()
}

func menuFolders() []string {
	folders := []string{}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, ".local/share/applications"))
	}
	return append(folders, "/usr/local/share/applications", "/usr/share/applications", "/var/lib/snapd/desktop/applications")
}

// programs lists the menu of the desktop. The id is the folder of a program with a slash at the end, because one
// program often consists of several, or its file when it has no folder of its own. What cannot be told from
// other programs while it runs is left out: Flatpak, AppImage, scripts of Python and similar.
func programs(folders []string) []map[string]string {
	out, seen := []map[string]string{}, map[string]bool{}
	files, special := []string{}, []string{}
	for _, folder := range folders {
		found, _ := filepath.Glob(filepath.Join(folder, "*.desktop"))
		files = append(files, found...)
	}
	// A line like "browser --app-id=mail" gives its name to the browser only when nothing else does.
	for pass := range 2 {
		if pass == 1 {
			files = special
		}
		for _, file := range files {
			entry := menuEntry(file)
			if entry["Type"] != "Application" || entry["NoDisplay"] == "true" || entry["Hidden"] == "true" || entry["Terminal"] == "true" {
				continue
			}
			if pass == 0 && hasArguments(entry["Exec"]) {
				special = append(special, file)
				continue
			}
			id := programOf(entry["Exec"])
			if id == "" || seen[id] || strings.ContainsAny(id, ",()") || id == "/opt/vpn-hub/" {
				continue
			}
			seen[id] = true
			icons.Store(id, entry["Icon"])
			out = append(out, map[string]string{"id": id, "name": entry["Name"]})
		}
	}
	return out
}

// menuEntry reads the main part of a .desktop file, with the name in the language of the person.
func menuEntry(file string) map[string]string {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	language, _, _ := strings.Cut(os.Getenv("LANG"), "_")
	entry, inside := map[string]string{}, false
	for _, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inside = line == "[Desktop Entry]"
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && inside {
			entry[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if name := entry["Name["+language+"]"]; name != "" {
		entry["Name"] = name
	}
	return entry
}

// Folders that many programs share.
var shared = []string{
	"/", "/bin", "/sbin", "/usr", "/usr/bin", "/usr/sbin", "/usr/games", "/usr/lib", "/usr/libexec", "/usr/share",
	"/usr/local", "/usr/local/bin", "/usr/local/games", "/usr/local/lib", "/opt", "/home", "/tmp",
}

func isShared(folder string) bool {
	home, _ := os.UserHomeDir()
	return slices.Contains(shared, folder) || filepath.Dir(folder) == "/home" ||
		(home != "" && (folder == home || filepath.Dir(folder) == home && slices.Contains([]string{"bin", "Downloads", "Desktop"}, filepath.Base(folder)))) ||
		strings.HasSuffix(folder, "/.local") || strings.HasSuffix(folder, "/.local/bin") || strings.HasSuffix(folder, "-linux-gnu")
}

var folderInScript = regexp.MustCompile(`/(?:usr/lib|usr/lib64|usr/share|usr/local/lib|opt)/[A-Za-z0-9._+/-]+`)

func wordsOf(command string) []string {
	words := strings.Fields(command)
	if len(words) > 0 && filepath.Base(words[0]) == "env" {
		words = words[1:]
		for len(words) > 0 && strings.Contains(words[0], "=") {
			words = words[1:]
		}
	}
	return words
}

// hasArguments is false for "program %U": the places of files and addresses do not count.
func hasArguments(command string) bool {
	words := wordsOf(command)
	return len(words) > 1 && slices.ContainsFunc(words[1:], func(word string) bool { return !strings.HasPrefix(word, "%") })
}

// These start other programs, or run them inside themselves.
var starters = regexp.MustCompile(`^(flatpak|snap|sh|bash|dash|zsh|busybox|env|sudo|pkexec|gapplication|gtk-launch|gio|xdg-open|dex|` +
	`(python|perl|ruby|lua|php|node|nodejs|java|gjs|gjs-console|mono|mono-sgen|wine|wine64)[0-9.-]*)$`)

// programOf finds what really runs behind a line of the menu.
func programOf(command string) string {
	words := wordsOf(command)
	if len(words) == 0 {
		return ""
	}
	file, err := exec.LookPath(strings.Trim(words[0], `"`))
	if err != nil {
		return ""
	}
	if name, ok := strings.CutPrefix(file, "/snap/bin/"); ok { // "name" or "name.part"
		name, _, _ = strings.Cut(name, ".")
		return "/snap/" + name + "/"
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil || strings.HasSuffix(strings.ToLower(real), ".appimage") {
		return ""
	}
	if starters.MatchString(filepath.Base(file)) || starters.MatchString(filepath.Base(real)) {
		return ""
	}
	folder := ownFolder(real)
	if isBinary(real) {
		if folder != "" {
			return folder
		}
		return real
	}
	if folder != "" && (hasBinary(folder) || hasBinary(filepath.Dir(real))) {
		return folder
	}
	script, err := os.ReadFile(real)
	if err != nil || len(script) > 256<<10 {
		return ""
	}
	first, _, _ := bytes.Cut(script, []byte("\n"))
	if !bytes.HasSuffix(bytes.TrimSpace(first), []byte("sh")) && !bytes.Contains(first, []byte("sh ")) {
		return ""
	}
	for _, path := range folderInScript.FindAllString(string(script), -1) {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() && !isShared(filepath.Clean(path)) && hasBinary(path) {
			return filepath.Clean(path) + "/"
		}
		if !info.IsDir() && isBinary(path) {
			return ownFolder(path)
		}
	}
	return ""
}

func ownFolder(file string) string {
	folder := filepath.Dir(file)
	if filepath.Base(folder) == "bin" && !isShared(folder) && !isShared(filepath.Dir(folder)) {
		folder = filepath.Dir(folder)
	}
	if isShared(folder) {
		return ""
	}
	return folder + "/"
}

func isBinary(file string) bool {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return false
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 4)
	_, err = f.Read(head)
	return err == nil && string(head) == "\x7fELF"
}

func hasBinary(folder string) bool {
	entries, _ := os.ReadDir(folder)
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return !strings.Contains(e.Name(), ".so") && isBinary(filepath.Join(folder, e.Name()))
	})
}

// icon gives the picture of a program as a PNG in base64, or nothing.
func icon(program string) any {
	name, _ := icons.Load(program)
	text, _ := name.(string)
	if text == "" {
		return nil
	}
	places := []string{text}
	if !strings.HasPrefix(text, "/") {
		text = filepath.Base(text)
		places = nil
		for _, size := range []string{"64x64", "48x48", "128x128", "256x256", "512x512", "32x32"} {
			places = append(places, "/usr/share/icons/hicolor/"+size+"/apps/"+text+".png")
		}
		places = append(places, "/usr/share/pixmaps/"+text+".png")
	}
	for _, place := range places {
		if info, err := os.Stat(place); err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			continue
		}
		picture, err := os.ReadFile(place)
		if err == nil && bytes.HasPrefix(picture, []byte("\x89PNG")) {
			return base64.StdEncoding.EncodeToString(picture)
		}
	}
	return nil
}
