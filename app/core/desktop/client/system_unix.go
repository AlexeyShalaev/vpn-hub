//go:build !windows

package client

import (
	"net"
	"time"
)

func dial() (net.Conn, error) { return net.DialTimeout("unix", Path, 2*time.Second) }
