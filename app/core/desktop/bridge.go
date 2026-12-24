package desktop

import (
	"encoding/json"
	"io"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// Bridge connects the window with the service: the window starts this program and talks to it over the
// standard input and output. What must happen on behalf of the person (their programs, their browser) is
// done here and not by the service, which has all rights.
func Bridge(in io.Reader, out io.Writer) {
	var line client.Link
	answer(in, out, func(method string, args json.RawMessage) (any, error) {
		if method == "web" {
			var ask client.WebRequest
			if err := json.Unmarshal(args, &ask); err != nil {
				return nil, err
			}
			return client.Web(ask)
		}
		if result, done, err := asPerson(method, args); done {
			return result, err
		}
		return line.Ask(method, args)
	})
}
