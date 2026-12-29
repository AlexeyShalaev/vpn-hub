package desktop

import (
	"encoding/json"
	"os/exec"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/programs"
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
	case "uninstall":
		return nil, true, asAdministrator("uninstall")
	case "open":
		return nil, true, asAdministrator("open")
	case "url":
		return nil, true, client.OpenURL(text)
	case "program":
		return nil, true, client.OpenProgram(text)
	}
	return nil, false, nil
}

// asAdministrator asks for the password and removes the app, or opens the internet when the service does not answer.
func asAdministrator(what string) error {
	command := "/Library/PrivilegedHelperTools/vpn-hub-service " + what
	return exec.Command("/usr/bin/osascript", "-e", `do shell script "`+command+`" with administrator privileges`).Run()
}
