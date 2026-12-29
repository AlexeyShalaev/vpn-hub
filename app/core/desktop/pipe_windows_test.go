package desktop

import (
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"golang.org/x/sys/windows"
)

// Only an administrator can open a pipe that belongs to the system. Without these rights the tests open one of their
// own, so that they also run on the computer of a developer.
func init() {
	if !windows.GetCurrentProcessToken().IsElevated() {
		pipeAccess = strings.NewReplacer("O:BA", "", "0x12019b", "GA").Replace(pipeAccess)
		client.IsService = func(*windows.SECURITY_DESCRIPTOR) bool { return true }
	}
}
