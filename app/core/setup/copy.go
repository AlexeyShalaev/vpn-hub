package setup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"
	"time"
)

// Copy is everything of a hub that moves to another place, in the file that the panel makes too.
type Copy struct {
	Data   []byte
	Master string // opens the file and stays the key of the hub
}

// nobody is the first administrator of a hub whose real one comes with the copy.
const nobody = "+10000000000"

// Move puts a hub on the server like "start" does, and everything of another hub into it. The wish has no phone when the
// owner of that hub has a login already. An error together with Started means that nobody knows whether the server has begun.
func Move(ctx context.Context, access Access, w Wish, c Copy) (Look, error) {
	ctx, done := context.WithTimeout(ctx, 10*time.Minute) // a big copy over a slow line
	defer done()
	if w.Phone == "" && w.Password == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		w.Phone, w.Password = nobody, "Aa1"+hex.EncodeToString(b)
	}
	if err := w.check(); err != nil {
		return Look{}, err
	}
	l, err := held.take(ctx, access)
	if err != nil {
		return Look{}, err
	}
	out, f, agreed, err := l.look(ctx, false, w.Agreed)
	if err != nil || !out.Ready || !agreed {
		return out, err
	}
	if err := l.put(ctx, path.Join(hubFolder, "copy"), c.Data); err != nil {
		return out, err
	}
	if err := l.start(ctx, f, w, &c); err != nil {
		known := (*Trouble)(nil)
		out.Started = errors.As(err, &known) && known.ID == "lost" // only its answer is lost: it may be at work
		return out, err
	}
	out.Started = true
	return out, nil
}

// put writes a file on the server that only an administrator can read.
func (l *line) put(ctx context.Context, name string, data []byte) error {
	command := "umask 077; mkdir -p " + quoted(path.Dir(name)) + " && cat >" + quoted(name+".part") + " && mv -f " + quoted(name+".part") + " " + quoted(name)
	in := io.Reader(bytes.NewReader(data))
	if l.ask {
		command = untilMark + command
		in = io.MultiReader(strings.NewReader(l.access.Password+"\n"+mark+"\n"), in)
	}
	_, err := l.raw(ctx, l.root+"sh -c "+quoted(command), in)
	if err != nil && !inTrouble(err) {
		return trouble("space", err.Error())
	}
	return err
}

// Drop takes away a hub that Move has begun: a hub works in one place only, and it goes on where it was before. The hub
// that somebody has used already stays.
func Drop(ctx context.Context, access Access) error {
	ctx, done := context.WithTimeout(ctx, 3*time.Minute)
	defer done()
	l, err := held.take(ctx, access)
	if err != nil {
		return err
	}
	said, err := l.script(ctx, dropScript)
	switch {
	case inTrouble(err):
		return err
	case err != nil:
		return trouble("unknown", err.Error())
	case last(said) == "seen":
		return trouble("moved_already", "")
	}
	return nil
}

const dropScript = `cd ` + hubFolder + ` 2>/dev/null && [ -f moving ] || { echo nothing; exit; }
if [ -f seen ]; then echo seen; exit; fi
if [ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline"; then kill -s TERM -- "-$(cat pid)"; sleep 2; fi
if [ -f /root/vpn-hub/.env ]; then
  cd /root/vpn-hub && docker compose down -v --timeout 20 >/dev/null 2>&1 || { [ -z "$(docker compose ps -q)" ] || exit 1; }
fi
cd / && rm -rf /root/vpn-hub ` + hubFolder + `
echo gone
`
