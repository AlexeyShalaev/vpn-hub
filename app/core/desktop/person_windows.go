package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"syscall"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/programs"
	"golang.org/x/sys/windows"
)

func asPerson(method string, args json.RawMessage) (any, bool, error) {
	text := ""
	_ = json.Unmarshal(args, &text)
	switch method {
	case "apps":
		found, err := programs.List()
		return found, true, err
	case "icon":
		return programs.Icon(text), true, nil
	case "open":
		return nil, true, openWithoutService()
	case "url":
		return nil, true, client.OpenURL(text)
	case "program":
		return nil, true, client.OpenProgram(text)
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
