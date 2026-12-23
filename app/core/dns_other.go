//go:build !darwin && (!linux || android)

package core

import (
	"context"

	LC "github.com/metacubex/mihomo/listener/config"
)

func networkDNS() []string { return nil } // the core finds them itself

func keepDNS(context.Context, LC.Tun) {} // only Linux forgets it
