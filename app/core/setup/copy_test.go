package setup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const smallHub = small + "port80=\n"

func TestAHubMovesToAServer(t *testing.T) {
	was := public
	public = func(netip.Addr) bool { return true }
	t.Cleanup(func() { public = was })
	for name, user := range map[string]string{"root": "root", "sudo asks for the password": "owner"} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			answer, code, last, sent := "started\n", 0, 0, []byte(nil)
			s.do = func(command, in string) (string, int) {
				if user == "owner" {
					var ok bool
					switch {
					case command == "id -u":
						return "1000\n", 0
					case command == "sudo -k -n true":
						return "", 1
					case !strings.HasPrefix(command, "sudo -k -S"):
						return "", 1
					}
					if in, ok = strings.CutPrefix(in, "right\nVPNHUB_GO\n"); !ok {
						return "", 1
					}
				}
				switch {
				case strings.Contains(command, "/var/lib/vpnhub-setup/copy.new"):
					sent = []byte(in)
					return "", code
				case strings.HasSuffix(command, "id -u") || in == "id -u":
					return "0\n", 0
				case strings.Contains(in, "Looks at a server"):
					return smallHub, 0
				}
				return answer, last
			}
			access, data := s.Access, []byte("VHB1\x00\r\n'$HOME`\xff")
			access.User = user
			looked, err := Move(t.Context(), access, Wish{Language: "ru"}, Copy{Data: data, Master: "the key of the hub"})
			if err != nil || !looked.Started {
				t.Fatalf("%+v %v", looked, err)
			}
			if !bytes.Equal(sent, data) {
				t.Errorf("came %q", sent)
			}
			script := s.heard[len(s.heard)-1]
			for _, one := range []string{">moving\nmv -f copy.new copy\n", "master='the key of the hub'\n", `"login":false`, `"master":"the key of the hub"`, "phone='+10000000000'", "password='Aa1"} {
				if !strings.Contains(script, one) {
					t.Errorf("no %s", one)
				}
			}
			if _, err = Move(t.Context(), access, Wish{Phone: "+12025550123", Password: "p4ss$word`id`"}, Copy{Data: data, Master: "the key of the hub"}); err != nil {
				t.Error(err)
			} else if script = s.heard[len(s.heard)-1]; !strings.Contains(script, `"login":true`) || !strings.Contains(script, "phone='+12025550123'") {
				t.Error("the login of the owner has not come")
			}
			last = -1 // the line breaks before the answer is here
			if looked, err := Move(t.Context(), access, Wish{}, Copy{Data: data, Master: "the key of the hub"}); id(err) != "lost" || !looked.Started {
				t.Errorf("%+v %v", looked, err)
			}
			last, answer = 0, "another\n"
			if looked, err = Move(t.Context(), access, Wish{}, Copy{Data: data, Master: "the key of the hub"}); id(err) != "another" || looked.Started {
				t.Error(err)
			}
			code = 1
			if _, err = Move(t.Context(), access, Wish{}, Copy{Data: data, Master: "the key of the hub"}); id(err) != "space" {
				t.Error(err)
			}
			for said, want := range map[string]string{"seen\n": "moved_already", "gone\n": "<nil>", "nothing\n": "<nil>"} {
				answer = said
				if err := Drop(t.Context(), access, "the key of the hub"); id(err) != want {
					t.Errorf("%s: %v", said, err)
				}
			}
		})
	}
}

func TestTheStateOfAMove(t *testing.T) {
	const begin = "moving=0123\nurl=https://203.0.113.7:8443\nkey=master\nstep=server ok\nstep=docker ok\nstep=hub ok\nstep=https ok\nstep=enter ok\n"
	got := read(begin+"step=restore run\n==log\n", stepsMove)
	if len(got.Steps) != 5 || got.Sent != "0123" || got.Steps[4].ID != "restore" || got.Steps[4].State != "run" {
		t.Errorf("%+v", got.Steps)
	}
	got = read(begin+"step=restore fail Копия повреждена\n==log\n", stepsMove)
	if got.Trouble == nil || got.Trouble.ID != "restore" || got.Trouble.Said != "Копия повреждена" {
		t.Errorf("%+v", got.Trouble)
	}
}

// The scripts of the server, as far as a shell without a server can run them.
func TestWhatIsWrittenOnTheServer(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no shell here")
	}
	root := filepath.ToSlash(t.TempDir())
	// what Docker does here: the real one must not hear of this
	docker := func(text string) {
		if err := os.WriteFile(filepath.Join(root, "docker"), []byte("#!/bin/sh\necho \"$*\" >>"+root+"/asked\n"+text+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	docker("")
	run := func(script string) string {
		t.Helper()
		for _, line := range strings.Split(script, "\n") {
			if strings.Contains(line, "grep") && strings.Contains(line, "the key") {
				t.Errorf("everybody on the server sees it: %s", line)
			}
		}
		script = strings.NewReplacer("/root/vpn-hub", root+"/hub", hubFolder, root+"/setup", "setsid nohup bash ./work.sh", "echo only=",
			"command -v docker", "command -v "+root+"/docker", "&& docker compose", "&& "+root+"/docker compose").Replace(script)
		command := exec.Command(sh, "-s")
		command.Stdin = strings.NewReader(script)
		out, err := command.CombinedOutput()
		if code := (*exec.ExitError)(nil); errors.As(err, &code) && len(out) == 0 {
			return "" // it has stopped, and the app tells of a failure
		} else if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return last(string(out))
	}
	there := func(name string) bool { _, err := os.Stat(filepath.Join(root, name)); return err == nil }
	put := func(name, text string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o700)
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := func(c *Copy) string {
		l := &line{at: netip.MustParseAddr("203.0.113.7")}
		first, err := l.wish(factsOf(smallHub), Wish{Phone: nobody, Password: "p4ss$word`id`"}, c)
		if err != nil {
			t.Fatal(err)
		}
		return launch(hubFolder, first)
	}
	mine, later := &Copy{Master: "the key", Data: []byte("1")}, &Copy{Master: "the key", Data: []byte("2")}
	of := func(c *Copy) string {
		text, _ := os.ReadFile(filepath.Join(root, "setup/moving"))
		return map[bool]string{true: "", false: string(text)}[strings.TrimSpace(string(text)) == c.Name()]
	}

	put("setup/copy.new", "1")
	if said := run(script(mine)); said != "started" || !there("setup/moving") || !there("setup/secret") || !there("setup/work.sh") {
		t.Fatalf("said %q", said)
	}
	put("hub/.env", "VPNHUB_MASTER_KEY=the key\n")
	if said := run(script(nil)); said != "another" || !there("setup/moving") {
		t.Errorf("an ordinary hub over one that moves: %q", said)
	}
	if said := run(script(&Copy{Master: "the"})); said != "another" {
		t.Errorf("another hub over one that moves: %q", said)
	}
	put("setup/copy.new", "1")
	if said := run(script(mine)); said != "started" || !there("setup/copy") || there("setup/copy.new") || there("setup/restored") || of(mine) != "" {
		t.Errorf("once more: %q", said)
	}
	put("setup/restored", mine.Name()+"\n")
	put("setup/copy.new", "1")
	_ = os.Remove(filepath.Join(root, "setup/secret"))
	if said := run(script(mine)); said != "started" || there("setup/copy") || there("setup/secret") {
		t.Errorf("the data is there already: %q", said)
	}
	if log, _ := os.ReadFile(filepath.Join(root, "setup/log")); strings.TrimSpace(string(log)) != "only= https" {
		t.Errorf("only the certificate is missing: %q", log)
	}

	// that move was called off, and now the hub comes with more than it had
	put("setup/copy.new", "2")
	put("setup/seen", "")
	if said := run(script(later)); said != "another" || of(mine) != "" || !there("hub/.env") || there("setup/copy.new") {
		t.Errorf("somebody may have used it: %q", said)
	}
	_ = os.Remove(filepath.Join(root, "setup/seen"))
	put("setup/copy.new", "2")
	docker("exit 1")
	if said := run(script(later)); said == "started" || !there("hub/.env") {
		t.Errorf("Docker does not answer: %q", said)
	}
	docker("")
	if said := run(script(later)); said != "started" || there("hub") || there("setup/restored") || !there("setup/secret") || of(later) != "" {
		t.Errorf("the earlier copy stays: %q", said)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "setup/copy")); string(text) != "2" {
		t.Errorf("the copy is %q", text)
	}

	put("hub/.env", "VPNHUB_MASTER_KEY=the key\n")
	put("setup/restored", mine.Name()+"\n")
	put("setup/seen", "")
	put("setup/copy.new", "1")
	_ = os.RemoveAll(filepath.Join(root, "hub")) // the person has deleted that hub
	if said := run(script(mine)); said != "started" || there("setup/restored") || !there("setup/secret") {
		t.Errorf("a new beginning: %q", said)
	}
	put("setup/restored", mine.Name()+"\n")
	if said := run(script(nil)); said != "started" || there("setup/restored") || there("setup/moving") {
		t.Errorf("a new hub: %q", said)
	}

	put("hub/.env", "VPNHUB_MASTER_KEY=the key\n")
	if said := run(drop("the key")); said != "nothing" || !there("setup") || !there("hub") {
		t.Errorf("a hub that has not moved is taken away: %q", said)
	}
	put("setup/moving", mine.Name())
	if said := run(drop("another key")); said != "nothing" || !there("setup") || !there("hub") {
		t.Errorf("the hub of somebody else is taken away: %q", said)
	}
	put("setup/seen", "")
	if said := run(drop("the key")); said != "seen" || !there("setup") {
		t.Errorf("a hub that works is taken away: %q", said)
	}
	_ = os.Remove(filepath.Join(root, "setup/seen"))
	docker("[ \"$2\" = ps ] || exit 1; echo it runs")
	if said := run(drop("the key")); said != "" || !there("setup") || !there("hub") {
		t.Errorf("it still runs: %q", said)
	}
	docker("exit 1")
	if said := run(drop("the key")); said != "" || !there("setup") || !there("hub") {
		t.Errorf("Docker does not answer: %q", said)
	}
	docker("[ \"$2\" = ps ] || exit 1") // there is nothing any more
	if said := run(drop("the key")); said != "gone" || there("setup") || there("hub") {
		t.Errorf("something is left: %q", said)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "asked")); !strings.Contains(string(text), "compose down -v --timeout 20\n") {
		t.Errorf("Docker has heard %q", text)
	}
}

// finish.py gives the copy to the hub.
func TestTheHubGetsTheCopy(t *testing.T) {
	var python string
	for _, one := range []string{"python3", "python"} {
		if at, err := exec.LookPath(one); err == nil && exec.Command(at, "-c", "").Run() == nil {
			python = at
			break
		}
	}
	if python == "" {
		t.Skip("no Python here")
	}
	program, err := parcel.ReadFile("server/finish.py")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("VHB1\x00\r\n--\xff"), 5000)
	var fields map[string][]string
	var came []byte
	bad := false
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "one"})
			_, _ = io.WriteString(w, "{}")
		case "/api/v1/admin/system/backups/import":
			file, _, err := r.FormFile("file")
			if err != nil || r.Header.Get("Cookie") != "session=one" {
				w.WriteHeader(400)
				return
			}
			came, _ = io.ReadAll(file)
			fields = r.MultipartForm.Value
			if bad {
				w.WriteHeader(400)
				_, _ = io.WriteString(w, `{"message": "Копия повреждена"}`)
				return
			}
			_, _ = io.WriteString(w, `{"ok": true}`)
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	}))
	defer hub.Close()
	finish := func(login bool) string {
		plan, _ := json.Marshal(map[string]any{"master": "it's", "login": login, "phone": "+12025550123", "password": "p4ss", "lang": "ru"})
		command := exec.Command(python, "-X", "utf8", "-c", unix(program))
		command.Env = append(os.Environ(), "HUB="+strings.TrimPrefix(hub.URL, "http://"), "SSH_USER=root")
		var text strings.Builder // as base64 writes it, in lines
		for rest := base64.StdEncoding.EncodeToString(data); rest != ""; {
			n := min(76, len(rest))
			text.WriteString(rest[:n] + "\n")
			rest = rest[n:]
		}
		command.Stdin = strings.NewReader(string(plan) + "\n" + text.String())
		out, _ := command.CombinedOutput()
		return strings.TrimSpace(strings.ReplaceAll(string(out), "\r", ""))
	}
	if said := finish(false); said != "enter run\nenter ok\nrestore run\nrestore ok" || !bytes.Equal(came, data) {
		t.Fatalf("%s, %d bytes", said, len(came))
	}
	if len(fields) != 1 || fields["key"][0] != "it's" {
		t.Errorf("%v", fields)
	}
	if finish(true); len(fields) != 3 || fields["phone"][0] != "+12025550123" || fields["password"][0] != "p4ss" {
		t.Errorf("%v", fields)
	}
	bad = true
	if said := finish(false); !strings.HasSuffix(said, "\nrestore fail Копия повреждена") {
		t.Error(said)
	}
}
