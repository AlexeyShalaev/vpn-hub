package programs

import (
	_ "embed"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

//go:embed list.ps1
var script string

var icons sync.Map // file name of a program → PNG in base64

// Icon gives the picture of a program as a PNG in base64, or nothing. List has to come first.
func Icon(program string) any {
	icon, _ := icons.Load(program)
	return icon
}

// List gives what is in the Start menu and what is running, by file name.
func List() ([]Program, error) {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	text, err := command.Output()
	if err != nil {
		return nil, err
	}
	out, seen := []Program{}, map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		var program struct{ File, Name, Icon string }
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &program) != nil || program.File == "" {
			continue
		}
		key := strings.ToLower(program.File)
		if seen[key] || strings.ContainsAny(program.File, ",()") {
			continue
		}
		seen[key] = true
		if program.Icon != "" {
			icons.Store(program.File, program.Icon)
		}
		out = append(out, Program{program.File, program.Name})
	}
	return out, nil
}
