//go:build !android

package core

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
)

// Door is a proxy (HTTP and SOCKS5) for the programs of this computer. Everything that comes in goes to the VPN,
// also from a program whose usual way is past it. Another person at the computer, or a page in a browser, could
// find the port, so there is no door without a password.
type Door struct {
	Port     int    `json:"port"`
	Password string `json:"password"`
}

// doorRules lead all of it to the VPN, but the networks of a file of the person to that file, see own.go.
const doorRules = "door"

// DoorUser is the login of the proxy.
const DoorUser = "vpnhub"

var door struct {
	asked Door
	open  C.InboundListener
}

func doorOf(settingsJSON string) Door {
	var set struct {
		Proxy Door `json:"proxy"`
	}
	_ = json.Unmarshal([]byte(settingsJSON), &set)
	return set.Proxy
}

// moveDoor opens, moves or closes the proxy. A busy port must not stop the VPN, the window tells about it.
// The caller holds mu.
func moveDoor(asked Door) {
	if door.open != nil && door.asked == asked {
		return
	}
	closeDoor()
	if asked.Port == 0 {
		return
	}
	next, err := openDoor(asked)
	if err != nil {
		note("the proxy for programs: %v", err)
		doorState.Store("busy")
		return
	}
	door.asked, door.open = asked, next
	doorState.Store("open")
}

func openDoor(asked Door) (C.InboundListener, error) {
	if asked.Port < 1024 || asked.Port > 65535 || len(asked.Password) < 12 {
		return nil, errors.New("a wrong port or a weak password")
	}
	next, err := inbound.NewMixed(&inbound.MixedOption{
		BaseOption: inbound.BaseOption{
			NameStr: "door", Listen: "127.0.0.1", Port: strconv.Itoa(asked.Port), SpecialRules: doorRules,
		},
		Users: inbound.AuthUsers{{Username: DoorUser, Password: asked.Password}},
		// no UDP: its part of SOCKS5 does not ask for the password
	})
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		if err = next.Listen(tunnel.Tunnel); err == nil || try == 3 {
			return next, err
		}
		time.Sleep(200 * time.Millisecond) // the previous one may still hold the port
	}
}

func closeDoor() {
	if door.open != nil {
		_ = door.open.Close()
	}
	door.asked, door.open = Door{}, nil
	doorState.Store("")
}
