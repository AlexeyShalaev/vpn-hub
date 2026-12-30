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
	case "open": // the service does not answer, an administrator can open the internet without it
		return nil, true, exec.Command("pkexec", "/opt/vpn-hub/vpnhub-service", "open").Run()
	case "url":
		return nil, true, client.OpenURL(text)
	case "program":
		return nil, true, client.OpenProgram(text)
	}
	return nil, false, nil
}
