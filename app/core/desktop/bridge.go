package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/move"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Bridge connects the window with the service: the window starts this program and talks to it over the
// standard input and output. What must happen on behalf of the person (their programs, their browser) is
// done here and not by the service, which has all rights.
func Bridge(in io.Reader, out io.Writer, version string) {
	var line client.Link
	defer keepHub(&line)()
	answer(in, out, func(method string, args json.RawMessage) (any, error) {
		if method == "web" {
			var ask client.WebRequest
			if err := json.Unmarshal(args, &ask); err != nil {
				return nil, err
			}
			return client.Web(ask)
		}
		if method == "terminal" {
			return terminal(args, version)
		}
		if method == "move" { // nobody at home needs to reach the service with all its rights
			ask := ""
			if err := json.Unmarshal(args, &ask); err != nil {
				return nil, err
			}
			if move.Listens(ask) {
				if _, err := line.Ask("letIn", nil); err != nil {
					return nil, err
				}
			}
			return move.Do(ask)
		}
		if method == "setup" { // the password of a server is nothing for the service either
			ask := ""
			if err := json.Unmarshal(args, &ask); err != nil {
				return nil, err
			}
			return setup.Do(context.Background(), ask)
		}
		if method == "home" { // the hub on this computer belongs to the person and not to the service
			ask := ""
			if err := json.Unmarshal(args, &ask); err != nil {
				return nil, err
			}
			return athome.Do(context.Background(), ask)
		}
		if result, done, err := asPerson(method, args); done {
			return result, err
		}
		return line.Ask(method, args)
	})
}

// keepHub looks after the hub of this computer until stop is called. The hub needs a moment to put everything on the disk,
// and if it needs longer, it ends by itself.
func keepHub(line *client.Link) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() {
		defer close(over)
		if h, err := athome.Of(); err == nil {
			go h.Daily(ctx, func() []athome.Remote {
				text := ""
				if state, err := line.Ask("read", json.RawMessage(`"state"`)); err == nil {
					_ = json.Unmarshal(state, &text)
				}
				return athome.Remotes(text)
			})
			h.Keep(ctx)
		}
	}()
	return func() {
		cancel()
		select {
		case <-over:
		case <-time.After(15 * time.Second):
		}
	}
}

// terminal carries out a command of the command line and gives its JSON. What the window has in common with it, plans for
// one, is written only there.
func terminal(args json.RawMessage, version string) (json.RawMessage, error) {
	var ask struct {
		Args         []string
		In, Language string
	}
	if err := json.Unmarshal(args, &ask); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	cli.Run(append([]string{"--json"}, ask.Args...), version, cli.IO{
		In: strings.NewReader(ask.In), Out: &out, Err: io.Discard, Env: os.Getenv, Environ: os.Environ, Language: ask.Language,
	})
	return json.RawMessage(bytes.TrimSpace(out.Bytes())), nil
}
