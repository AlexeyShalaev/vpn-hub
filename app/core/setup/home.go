package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Hub is one that runs on the computer of the person.
type Hub struct {
	Address, Cookie string // 127.0.0.1:20000, and what the owner is known by
	// Run carries out a Python program. in is what it reads, line hears each line that it says
	Run func(ctx context.Context, program string, environment []string, in io.Reader, line func(string)) error
}

var stepsHome = []Step{
	{ID: "server", Title: Words{"Подготовка сервера", "Preparing the server"}},
	{ID: "vpn", Title: Words{"Хаб входит на сервер", "The hub comes in to the server"}},
	{ID: "xray", Title: Words{"VPN: Xray", "VPN: Xray"}},
	{ID: "xray_xhttp", Title: Words{"VPN: Xray", "VPN: Xray"}},
	{ID: "awg", Title: Words{"VPN: AmneziaWG", "VPN: AmneziaWG"}},
}

const (
	stateHome = "cd " + vpnFolder + ` 2>/dev/null && {
[ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline" && echo alive=1
sed 's/^/step=/' steps 2>/dev/null
echo ==log
tail -n 150 log
}
:
`
	takeKey = "cd " + vpnFolder + " && cat user key && cd / && rm -rf " + vpnFolder
)

// Add gets a server ready, tells the hub about it and has a VPN put there. tell hears of each change. Doing it once more
// goes on from the same place.
func Add(ctx context.Context, hub Hub, access Access, w Wish, tell func(State)) error {
	l, err := held.take(ctx, access)
	if err != nil {
		return err
	}
	looked, f, agreed, err := l.look(ctx, true, w.Agreed)
	if err != nil {
		return err
	}
	if !looked.Ready || !agreed {
		return trouble("changed", "")
	}
	plan, err := json.Marshal(l.plan(f, w))
	if err != nil {
		return err
	}
	files := file("wish", fmt.Sprintf("login=%s\nssh=%d\nmirror=%s\nfree=", quoted(l.access.User), l.access.Port, quoted(f.mirror())))
	if err := l.launch(ctx, vpnFolder, files+"only=server\n"); err != nil {
		if known := (*Trouble)(nil); !errors.As(err, &known) || known.ID != "running" {
			return err
		}
	}
	lost := 0
	for {
		said, err := l.script(ctx, stateHome)
		if err != nil {
			if lost++; lost > 20 || ctx.Err() != nil {
				return err
			}
			time.Sleep(lookAgain)
			if again, err := held.take(ctx, access); err == nil {
				l = again
			}
			continue
		}
		lost = 0
		now := read(said, stepsHome)
		if now.Trouble != nil {
			tell(now)
			return now.Trouble
		}
		tell(State{Running: true, Steps: now.Steps, Log: now.Log})
		if !now.Running {
			break
		}
		time.Sleep(lookAgain)
	}
	said, err := l.script(ctx, takeKey)
	if err != nil {
		return err
	}
	user, key, _ := strings.Cut(said, "\n")

	done := []string{"step=server ok"}
	show := func(end string) State {
		now := read(strings.Join(done, "\n")+"\n"+end+"\n", stepsHome)
		tell(now)
		return now
	}
	show("alive=1")
	program, err := parcel.ReadFile("server/finish.py")
	if err != nil {
		return err
	}
	environment := []string{"HUB=" + hub.Address, "HUB_COOKIE=" + hub.Cookie, "SSH_USER=" + strings.TrimSpace(user)}
	err = hub.Run(ctx, unix(program), environment, strings.NewReader(string(plan)+"\n"+key), func(line string) {
		done = append(done, "step="+line)
		show("alive=1")
	})
	if err != nil {
		now := show("")
		if at := slices.IndexFunc(now.Steps, func(one Step) bool { return one.ID == "vpn" && one.State == "fail" }); at >= 0 {
			return trouble("vpn_home", now.Steps[at].Text.Ru)
		}
		if now.Trouble != nil && now.Trouble.ID != "stopped" {
			return now.Trouble
		}
		return trouble("unknown", err.Error())
	}
	now := show("step=end ok")
	now.Done = true
	tell(now)
	return nil
}

var lookAgain = 3 * time.Second
