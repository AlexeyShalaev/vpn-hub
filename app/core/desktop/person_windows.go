package desktop

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

//go:embed programs.ps1
var programsScript string

var icons sync.Map // file name of a program → PNG in base64

func asPerson(method string, args json.RawMessage) (any, bool, error) {
	text := ""
	_ = json.Unmarshal(args, &text)
	switch method {
	case "apps":
		found, err := programs()
		return found, true, err
	case "icon":
		icon, _ := icons.Load(text)
		return icon, true, nil
	case "open":
		return nil, true, openWithoutService()
	case "url":
		return nil, true, openURL(text)
	}
	return nil, false, nil
}

// openWithoutService asks an administrator to open the internet when the service does not answer.
func openWithoutService() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	const script = "exit (Start-Process -FilePath $env:VPNHUB -ArgumentList open -Verb RunAs -WindowStyle Hidden -Wait -PassThru).ExitCode"
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script)
	command.Env = append(os.Environ(), "VPNHUB="+program)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return command.Run()
}

func openURL(text string) error {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" {
		return errors.New("not a web page")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(u.String())
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// programs lists what is in the Start menu and what is running, by file name.
func programs() ([]map[string]string, error) {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", programsScript)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	text, err := command.Output()
	if err != nil {
		return nil, err
	}
	out, seen := []map[string]string{}, map[string]bool{}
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
		out = append(out, map[string]string{"id": program.File, "name": program.Name})
	}
	return out, nil
}
