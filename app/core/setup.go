//go:build !ios

package core

import (
	"context"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Setup puts a hub on a server of the person, see setup.Do.
func Setup(ask string) (string, error) { return setup.Do(context.Background(), ask) }
