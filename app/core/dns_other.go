//go:build !darwin && !windows && (!linux || android)

package core

import (
	"context"

	LC "github.com/metacubex/mihomo/listener/config"
)

func networkDNS() []string { return nil } // the core finds them itself

func keepDNS(context.Context, LC.Tun) {} // Linux and Windows forget it
