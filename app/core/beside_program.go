//go:build darwin || windows

package core

import (
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

// ofVPN tells that another VPN opened the connection. The core looks for the program by the source of the connection only.
// That is enough here: these systems give no source to two connections at once. Linux does, see there.
func ofVPN(m *C.Metadata, helper C.RuleMatchHelper) bool {
	if helper.FindProcess == nil {
		return false
	}
	helper.FindProcess()
	return isVPN(m.Process, m)
}

func knowPrograms(*config.Config) {}
