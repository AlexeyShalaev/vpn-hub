package setup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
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

// Name tells one copy from another: the server keeps it next to what it has made of the copy.
func (c Copy) Name() string {
	sum := sha256.Sum256(c.Data)
	return hex.EncodeToString(sum[:12])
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
	if err := l.put(ctx, path.Join(hubFolder, "copy.new"), c.Data); err != nil {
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

// Drop takes away a hub that Move has begun: a hub works in one place only, and it goes on where it was before. master is its
// key: the hub of somebody else stays, and so does one whose end was seen, for it may have been used.
func Drop(ctx context.Context, access Access, master string) error {
	ctx, done := context.WithTimeout(ctx, 3*time.Minute)
	defer done()
	l, err := held.take(ctx, access)
	if err != nil {
		return err
	}
	said, err := l.script(ctx, drop(master))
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

// others is true for a shell when the hub on the server has another key. The key itself is not among the words of a command:
// everybody on the server can see those.
func others(master string) string {
	return "[ -f /root/vpn-hub/.env ] && ! grep -qsxF -f - /root/vpn-hub/.env <<'" + end + "'\nVPNHUB_MASTER_KEY=" + master + "\n" + end + "\n"
}

// takeAway deletes the hub with its data. When Docker does not tell that nothing of it runs any more, that is a failure.
const takeAway = `if [ -f /root/vpn-hub/.env ] && command -v docker >/dev/null; then
  (cd /root/vpn-hub && docker compose down -v --timeout 20 >/dev/null 2>&1) ||
    { left=$(cd /root/vpn-hub && docker compose ps -aq) && [ -z "$left" ]; } || exit 1
fi
rm -rf /root/vpn-hub
`

func drop(master string) string {
	return "cd " + hubFolder + " 2>/dev/null && [ -f moving ] || { echo nothing; exit; }\nif " + others(master) + `then echo nothing; exit; fi
if [ -f seen ] && [ -f /root/vpn-hub/.env ]; then echo seen; exit; fi
if [ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline"; then kill -s TERM -- "-$(cat pid)"; sleep 2; fi
` + takeAway + "cd / && rm -rf " + hubFolder + "\necho gone\n"
}
