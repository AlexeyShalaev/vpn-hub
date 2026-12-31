package setup

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Step is one line of the installation.
type Step struct {
	ID    string `json:"id"`
	State string `json:"state"` // wait, run, ok or fail
	Title Words  `json:"title"`
	Text  Words  `json:"text"`
}

// State is how far the server is.
type State struct {
	Running bool     `json:"running"`
	Done    bool     `json:"done"`
	Steps   []Step   `json:"steps"`
	Trouble *Trouble `json:"trouble,omitempty"`
	URL     string   `json:"url,omitempty"`  // of the panel
	Key     string   `json:"key,omitempty"`  // opens the copies of the hub, only when it is done
	Sent    string   `json:"sent,omitempty"` // which copy it is of, see Copy
	Log     string   `json:"log"`
}

const stateScript = `cd /var/lib/vpnhub-setup 2>/dev/null && {
[ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline" && echo alive=1
[ -f moving ] && echo "moving=$(cat moving)"
sed -n 's/^VPNHUB_BASE_URL=/url=/p; s/^VPNHUB_MASTER_KEY=/key=/p' /root/vpn-hub/.env 2>/dev/null
sed 's/^/step=/' steps 2>/dev/null
echo ==log
tail -n 150 log
}
:
`

var steps = []Step{
	{ID: "server", Title: Words{"Подготовка сервера", "Preparing the server"}},
	{ID: "docker", Title: Words{"Docker", "Docker"}},
	{ID: "hub", Title: Words{"Хаб", "The hub"}},
	{ID: "https", Title: Words{"Защищённый адрес", "A protected address"}},
	{ID: "vpn", Title: Words{"Хаб входит на свой сервер", "The hub comes in to its own server"}},
	{ID: "xray", Title: Words{"VPN: Xray", "VPN: Xray"}},
	{ID: "xray_xhttp", Title: Words{"VPN: Xray", "VPN: Xray"}},
	{ID: "awg", Title: Words{"VPN: AmneziaWG", "VPN: AmneziaWG"}},
}

// stepsMove are for a hub that comes from elsewhere: it has its servers already.
var stepsMove = append(slices.Clone(steps[:4]), Step{ID: "restore", Title: Words{"Люди, серверы и ключи", "People, servers and keys"}})

func (l *line) state(ctx context.Context) (State, error) {
	said, err := l.script(ctx, stateScript)
	if err != nil {
		return State{}, err
	}
	list := steps
	if strings.Contains("\n"+said, "\nmoving=") {
		list = stepsMove
	}
	out := read(said, list)
	if !out.Running {
		l.judge(ctx, &out)
	}
	if !out.Done {
		out.Key = ""
	} else if _, err := l.script(ctx, "touch /var/lib/vpnhub-setup/seen"); err != nil {
		return State{}, err // it would tell of its end once more, and that is better than never
	}
	return out, nil
}

type reached map[string][2]string // the last state of a step, and the words after it

// read understands what stateScript has said.
func read(said string, steps []Step) State {
	head, log, _ := strings.Cut(said, "==log\n")
	out, at := State{Log: strings.TrimSpace(log)}, reached{}
	for _, one := range strings.Split(head, "\n") {
		name, value, _ := strings.Cut(strings.TrimSpace(one), "=")
		switch name {
		case "alive":
			out.Running = true
		case "url":
			out.URL = value
		case "key":
			out.Key = value
		case "moving":
			out.Sent = value
		case "step":
			parts := strings.SplitN(value+"  ", " ", 3)
			at[parts[0]] = [2]string{parts[1], strings.TrimSpace(parts[2])}
		}
	}
	if len(at) == 0 && !out.Running {
		out.Trouble = trouble("nothing", "")
		return out
	}
	for _, step := range steps {
		now, seen := at[step.ID]
		if step.State = now[0]; !seen {
			if step.State = "wait"; strings.HasPrefix(step.ID, "xray") && at["awg"][0] != "" || step.ID == "xray_xhttp" {
				continue // the other Xray is there
			}
		} else if step.ID == "server" && now[0] == "wait" {
			step.State, step.Text = "run", Words{"Новый сервер ставит свои обновления, это до 10 минут", "The new server installs its own updates, up to 10 minutes"}
		} else if step.ID == "https" && now[0] == "ok" {
			step.Text = Words{out.URL, out.URL}
		} else if now[1] != "" {
			step.Text = Words{now[1], now[1]}
		}
		out.Steps = append(out.Steps, step)
	}
	if out.Running {
		return out
	}
	if at["enter"][0] == "fail" {
		out.Trouble = trouble("enter", at["enter"][1])
	} else if failed := slices.IndexFunc(out.Steps, func(one Step) bool { return one.State == "fail" && one.ID != "https" }); failed >= 0 && at["end"][0] == "" {
		step := out.Steps[failed]
		switch id := step.ID; {
		case id == "vpn" && step.Text.Ru == "" || id == "server":
			out.Trouble = trouble(id, "")
		case id == "docker" || id == "hub":
			out.Trouble = trouble(cause(id, out.Log), "")
		case id == "restore":
			out.Trouble = trouble(id, step.Text.Ru)
		default:
			out.Trouble = trouble("protocol", step.Text.Ru)
		}
	} else if at["end"][0] == "" {
		out.Trouble = trouble("stopped", "")
	}
	return out
}

// cause looks for a reason that the person can do something about.
func cause(step, log string) string {
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(one string) bool { return strings.Contains(log, one) })
	}
	switch {
	case has("no space left on device", "not enough free space", "You don't have enough free space"):
		return "space"
	case has("port is already allocated", "address already in use"):
		return "port_taken"
	case step == "hub" && has("Pulling the images") && !has("Starting…"):
		return "download"
	}
	return step
}

// judge finds out whether the panel opens from here: that is what the person is going to do, and the server cannot know it.
func (l *line) judge(ctx context.Context, s *State) {
	if s.Trouble != nil || s.URL == "" {
		return
	}
	https := slices.IndexFunc(s.Steps, func(one Step) bool { return one.ID == "https" })
	if opens(ctx, s.URL+"/healthz") { // the certificate may have come later
		s.Done, s.Steps[https].State, s.Steps[https].Text = true, "ok", Words{s.URL, s.URL}
		return
	}
	id := "https"
	if s.Steps[https].State == "ok" {
		id = "port_panel"
	} else if !answers(ctx, net.JoinHostPort(l.at.String(), "80")) {
		id = "port80"
	}
	s.Trouble = trouble(id, "")
	if id != "https" {
		s.Trouble.Steps = openPorts(facts{"hub": s.URL}.port())
	}
}

var opens = func(ctx context.Context, url string) bool {
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	answer, err := client.Do(ask)
	if err != nil {
		return false
	}
	_ = answer.Body.Close()
	return answer.StatusCode == http.StatusOK
}

var answers = func(ctx context.Context, address string) bool {
	conn, err := (&net.Dialer{Timeout: 7 * time.Second}).DialContext(ctx, "tcp", address)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}
