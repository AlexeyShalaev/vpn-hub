package setup

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// server answers like sshd. What it does with a command is up to the test.
type server struct {
	Access
	sync.Mutex
	password string
	key      ssh.PublicKey // lets in too
	only     bool          // with a key and never with a password
	visits   int
	mute     atomic.Bool // the next sign of life is not answered
	heard    []string    // the commands with what came over the standard input
	do       func(command, in string) (string, int)
	shell    func(ssh.Channel)
	stop     func() // nobody comes in any more
}

func newServer(t *testing.T) *server {
	t.Helper()
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	own, _ := ssh.NewSignerFromKey(private)
	s := &server{password: "right"}
	s.do = func(command, _ string) (string, int) {
		if command == "id -u" {
			return "0\n", 0
		}
		return "", 0
	}
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if s.key != nil && string(key.Marshal()) == string(s.key.Marshal()) {
			return nil, nil
		}
		return nil, io.EOF
	}}
	config.PasswordCallback = func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		s.Lock()
		defer s.Unlock()
		if string(password) == s.password && !s.only {
			return nil, nil
		}
		return nil, io.EOF
	}
	config.AddHostKey(own)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.stop = func() { _ = listener.Close() }
	t.Cleanup(func() { held.drop(); s.stop() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			if s.only {
				config.PasswordCallback = nil
			}
			go s.serve(conn, config)
		}
	}()
	at := listener.Addr().(*net.TCPAddr)
	s.Access = Access{Host: "127.0.0.1", Port: at.Port, Password: "right"}
	return s
}

func (s *server) serve(conn net.Conn, config *ssh.ServerConfig) {
	line, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer line.Close()
	s.Lock()
	s.visits++
	s.Unlock()
	go func() {
		for one := range requests {
			if !s.mute.Swap(false) {
				_ = one.Reply(true, nil)
			}
		}
	}()
	for one := range channels {
		channel, asks, err := one.Accept()
		if err != nil {
			return
		}
		go func() {
			for ask := range asks {
				_ = ask.Reply(true, nil)
				switch ask.Type {
				case "exec":
					var command struct{ Text string }
					_ = ssh.Unmarshal(ask.Payload, &command)
					go func() {
						in, _ := io.ReadAll(channel)
						s.Lock()
						s.heard = append(s.heard, command.Text+"\n"+string(in))
						s.Unlock()
						out, code := s.do(command.Text, string(in))
						if code < 0 {
							_ = line.Close()
							return
						}
						_, _ = io.WriteString(channel, out)
						_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{uint32(code)}))
						_ = channel.Close()
					}()
				case "shell":
					go func() { s.shell(channel); _ = channel.Close() }()
				}
			}
		}()
	}
}

func id(err error) string {
	if known, ok := err.(*Trouble); ok {
		return known.ID
	}
	return fmt.Sprint(err)
}

func TestComingIn(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	open1, _ := ssh.MarshalPrivateKey(private, "")
	locked, _ := ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte("secret"))
	signer, _ := ssh.NewSignerFromKey(private)
	plain, closed := string(pem.EncodeToMemory(open1)), string(pem.EncodeToMemory(locked))

	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := silent.Addr().(*net.TCPAddr).Port
	_ = silent.Close()

	for name, one := range map[string]struct {
		only   bool
		change func(*Access)
		want   string
	}{
		"password":         {false, func(*Access) {}, "<nil>"},
		"another password": {false, func(a *Access) { a.Password = "wrong" }, "wrong_password"},
		"nobody there":     {false, func(a *Access) { a.Port = nobody }, "no_answer"},
		"no address":       {false, func(a *Access) { a.Host = " " }, "no_answer"},
		"another server":   {false, func(a *Access) { a.Fingerprint = "SHA256:other" }, "stranger"},
		"only a key":       {true, func(*Access) {}, "only_key"},
		"key":              {true, func(a *Access) { a.Password, a.Key = "", plain }, "<nil>"},
		"key in one line":  {true, func(a *Access) { a.Password, a.Key = "", strings.ReplaceAll(plain, "\n", " ") }, "<nil>"},
		"key from Windows": {true, func(a *Access) { a.Password, a.Key = "", strings.ReplaceAll(plain, "\n", "\r\n") }, "<nil>"},
		"locked key":       {true, func(a *Access) { a.Password, a.Key = "", closed }, "key_locked"},
		"its password":     {true, func(a *Access) { a.Password, a.Key, a.Passphrase = "", closed, "secret" }, "<nil>"},
		"not its password": {true, func(a *Access) { a.Password, a.Key, a.Passphrase = "", closed, "other" }, "wrong_passphrase"},
		"public key":       {true, func(a *Access) { a.Password, a.Key = "", string(ssh.MarshalAuthorizedKey(signer.PublicKey())) }, "bad_key"},
		"key of PuTTY":     {true, func(a *Access) { a.Password, a.Key = "", "PuTTY-User-Key-File-3: ssh-ed25519" }, "key_putty"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.only, s.key = one.only, signer.PublicKey()
			a := s.Access
			one.change(&a)
			l, err := open(t.Context(), a)
			if got := id(err); got != one.want {
				t.Fatalf("got %s, want %s", got, one.want)
			}
			if err == nil {
				if !strings.HasPrefix(l.fingerprint, "SHA256:") || !l.at.IsLoopback() {
					t.Errorf("%q %v", l.fingerprint, l.at)
				}
				l.close()
			}
		})
	}
}

func TestAnotherKeyIsNotTried(t *testing.T) {
	s := newServer(t)
	s.key = nil
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(private, "")
	a := s.Access
	a.Password, a.Key = "", string(pem.EncodeToMemory(block))
	if _, err := open(t.Context(), a); id(err) != "wrong_key" {
		t.Error(err)
	}
}

// The password goes to sudo only when sudo is going to ask for it: otherwise the shell would run it as a command.
func TestTheRightsOfAnAdministrator(t *testing.T) {
	for name, one := range map[string]struct {
		free, rights bool
		password     string
		want, first  string
	}{
		"sudo that asks":             {false, true, "right", "<nil>", "right\nVPNHUB_GO\nid -u"},
		"sudo that does not ask":     {true, true, "right", "<nil>", "id -u"},
		"not allowed":                {false, false, "right", "no_root", ""},
		"a key and sudo that asks":   {false, true, "", "no_root", ""},
		"a key and sudo without ask": {true, true, "", "<nil>", "id -u"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.do = func(command, in string) (string, int) {
				switch {
				case command == "id -u":
					return "1000\n", 0
				case command == "sudo -k -n true":
					return "", map[bool]int{true: 0, false: 1}[one.free]
				case strings.HasPrefix(command, "sudo -k -S") && one.rights && strings.HasPrefix(in, "right\nVPNHUB_GO\n"), strings.HasPrefix(command, "sudo -n sh") && one.free:
					return "0\n", 0
				}
				return "", 1
			}
			a := s.Access
			a.User = "owner"
			l, err := open(t.Context(), a)
			if err != nil {
				t.Fatal(err)
			}
			defer l.close()
			l.access.Password = one.password
			if got := id(l.rise(t.Context())); got != one.want {
				t.Fatalf("got %s, want %s", got, one.want)
			}
			if one.want == "<nil>" {
				if _, err := l.script(t.Context(), "id -u"); err != nil {
					t.Fatal(err)
				}
				_, in, _ := strings.Cut(s.heard[len(s.heard)-1], "\n")
				if !strings.HasPrefix(in, one.first) {
					t.Errorf("came %q", in)
				}
			}
			for _, one := range s.heard {
				if command, _, _ := strings.Cut(one, "\n"); strings.Contains(command, "right") {
					t.Errorf("the password is seen in the list of programs: %s", command)
				}
			}
		})
	}
}

// sudo may have read the password or not: either way the shell gets the script and nothing else.
func TestThePasswordIsNotACommand(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no shell here")
	}
	for name, left := range map[string]string{"read": "", "not read": "echo stolen; (\n", "with a backslash": "a\\\n"} {
		command := exec.Command(sh, "-c", afterMark)
		command.Stdin = strings.NewReader(left + mark + "\necho \"[of the script]\"\n")
		if out, err := command.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "[of the script]" {
			t.Errorf("%s: %q %v", name, out, err)
		}
	}
}

func TestANewPassword(t *testing.T) {
	const fresh = "Long-Enough-1"
	was := rest
	rest = 0
	t.Cleanup(func() { rest = was })
	for name, one := range map[string]struct {
		takes, gone bool
		want        string
	}{"taken": {true, false, "<nil>"}, "refused": {false, false, "password_refused"}, "taken and then silent": {true, true, "password_unsure"}} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.do = func(command, _ string) (string, int) {
				if s.password == "right" {
					return "Password change required but no TTY available.\n", 1
				}
				return "0\n", 0
			}
			s.shell = func(channel ssh.Channel) {
				in := bufio.NewReader(channel)
				answer := func(question string) string {
					_, _ = io.WriteString(channel, question)
					said, _ := in.ReadString('\n')
					return strings.TrimSpace(said)
				}
				if answer("You must change your password now.\r\nCurrent password: ") != "right" {
					return
				}
				if a, b := answer("\r\nNew password: "), answer("\r\nRetype new password: "); a == fresh && b == fresh && one.takes {
					s.Lock()
					s.password = fresh
					if one.gone {
						s.stop()
					}
					s.Unlock()
				}
			}
			_, err := held.take(t.Context(), s.Access)
			if known := (*Trouble)(nil); !errors.As(err, &known) || known.ID != "password_expired" || !strings.HasPrefix(known.Fingerprint, "SHA256:") {
				t.Fatalf("%+v", err)
			}
			if got := id(renew(t.Context(), s.Access, fresh)); got != one.want {
				t.Errorf("got %s, want %s", got, one.want)
			}
		})
	}
	if got := id(renew(t.Context(), Access{Host: "127.0.0.1", Port: 1}, "short")); got != "password_refused" {
		t.Error(got)
	}
}

// The network has gone and nobody says so.
func TestASilentServer(t *testing.T) {
	s := newServer(t)
	l, err := held.take(t.Context(), s.Access)
	if err != nil {
		t.Fatal(err)
	}
	was := silence
	silence = 100 * time.Millisecond
	t.Cleanup(func() { silence = was })
	a := l.access
	if same, err := held.take(t.Context(), a); err != nil || same != l {
		t.Errorf("another line: %v", err)
	}
	s.mute.Store(true)
	if again, err := held.take(t.Context(), a); err != nil || again == l || s.mute.Load() {
		t.Errorf("%v, the same line: %v", err, again == l)
	}
	ctx, done := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer done()
	s.do = func(string, string) (string, int) { <-t.Context().Done(); return "", 0 }
	if _, err := held.line.raw(ctx, "sleep", nil); id(err) != "lost" {
		t.Error(err)
	}
}

func TestPasswordsOfThePanel(t *testing.T) {
	for password, want := range map[string]bool{"p4ssword": true, "password": false, "my_secret_word": false, "my-secret-word": true, "Password": true, "пароль12": true, "12345678": false, "1234567a": true, "a1": false} {
		w := Wish{Phone: "+12025550123", Password: password}
		if got := w.check() == nil; got != want {
			t.Errorf("%s: %v", password, got)
		}
	}
}

const small = `system=ubuntu
version=24.04
name=Ubuntu 24.04.3 LTS
arch=x86_64
memory=961
swap=0
disk=17000
box=kvm
packages=apt-get
has_bash=1
has_curl=1
has_setsid=1
listens=1
ghcr=401
dockerhub=401
spare=401
certificates=200
country=NL
end=1
`

func levels(found []Finding) string {
	var out []string
	for _, one := range found {
		if one.Level != fine {
			out = append(out, one.ID+":"+one.Level)
		}
		if one.Title.Ru == "" || one.Title.En == "" || one.Text.Ru == "" || one.Text.En == "" || strings.Contains(fmt.Sprint(one), "%!") {
			out = append(out, fmt.Sprintf("words of %+v", one))
		}
	}
	return strings.Join(out, " ")
}

func TestTheCheck(t *testing.T) {
	for name, one := range map[string]struct {
		more, want string
		port       int
		protocols  string
	}{
		"a small new server":        {"", "memory:fix docker:fix", 8443, "xray awg"},
		"enough memory and Docker":  {"memory=2000\ndocker=Docker version 29\ncompose=1", "", 8443, "xray awg"},
		"too small":                 {"memory=240\ndisk=2000", "memory:stop disk:stop docker:fix", 8443, "xray awg"},
		"old system":                {"version=18.04", "system:stop memory:fix docker:fix", 8443, "xray awg"},
		"unknown system":            {"system=astra", "system:ask memory:fix docker:fix", 8443, "xray awg"},
		"router":                    {"packages=", "system:stop memory:fix docker:fix", 8443, "xray awg"},
		"32 bits":                   {"arch=i686", "arch:stop memory:fix docker:fix", 8443, "xray awg"},
		"OpenVZ":                    {"box=openvz", "box:ask memory:fix docker:fix", 8443, "xray awg"},
		"a site":                    {"port80=nginx\nport443=nginx", "memory:fix port80:ask port443:fix docker:fix", 8443, "xray_xhttp awg"},
		"a container on 80":         {"port80=docker-proxy\nboxes=shop", "memory:fix port80:stop docker:fix others:ask", 8443, "xray awg"},
		"another panel":             {"port8443=x-ui", "memory:fix panel:fix docker:fix", 9443, "xray awg"},
		"no port at all":            {"port8443=a\nport9443=b\nport10443=c", "memory:fix panel:stop docker:fix", 0, "xray awg"},
		"Amnezia":                   {"port443=docker-proxy\nboxes=amnezia-xray amnezia-awg2\ndocker=Docker\ncompose=1", "memory:fix", 8443, "xray awg"},
		"Podman":                    {"docker=podman version 5", "memory:fix docker:stop", 8443, "xray awg"},
		"Docker Hub is closed":      {"dockerhub=403", "memory:fix docker:fix downloads:fix", 8443, "xray awg"},
		"no way to the database":    {"dockerhub=403\nspare=000", "memory:fix docker:fix downloads:stop", 8443, "xray awg"},
		"GitHub is closed":          {"ghcr=000", "memory:fix docker:fix downloads:stop", 8443, "xray awg"},
		"no certificates":           {"certificates=000", "memory:fix docker:fix certificates:ask", 8443, "xray awg"},
		"nothing to ask with":       {"ghcr=\ndockerhub=\nspare=\ncertificates=\nlistens=", "memory:fix docker:fix", 8443, "xray awg"},
		"a hub":                     {"hub=https://203.0.113.7:9443\nworks=1\nport80=docker-proxy", "hub:stop", 9443, "xray awg"},
		"a hub with a domain":       {"hub=https://vpn.example.com\nworks=1\nbegun=end ok\nseen=1", "hub:stop", 443, "xray awg"},
		"a hub in another folder":   {"hub=https://203.0.113.7:8443\nworks=1\nfolder=/opt/hub\nbegun=end fail", "hub:stop", 8443, "xray awg"},
		"only for that computer":    {"hub=http://localhost:8000\nworks=1\nfolder=/home/a/vpn-hub", "hub:stop", 8000, "xray awg"},
		"data without a hub":        {"left=1", "left:stop memory:fix docker:fix", 8443, "xray awg"},
		"the end nobody has seen":   {"hub=https://203.0.113.7:8443\nworks=1\nbegun=end ok", "hub:fix", 8443, "xray awg"},
		"a hub that was deleted":    {"begun=end ok", "memory:fix docker:fix", 8443, "xray awg"},
		"an installation cut short": {"hub=https://203.0.113.7:8443\nbegun=https fail", "hub:fix", 8443, "xray awg"},
	} {
		f := factsOf(small + one.more)
		if got := levels(f.findings(false, false)); got != one.want {
			t.Errorf("%s: got  %s\nwant %s", name, got, one.want)
		}
		if got := f.port(); got != one.port {
			t.Errorf("%s: port %d", name, got)
		}
		if got := strings.Join(f.protocols(), " "); got != one.protocols {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got := levels(factsOf(small).findings(true, false)); !strings.HasPrefix(got, "address:stop") {
		t.Error(got)
	}
}

func TestPublic(t *testing.T) {
	for at, want := range map[string]bool{"8.8.8.8": true, "10.0.0.1": false, "192.168.1.1": false, "100.64.0.1": false, "127.0.0.1": false, "2001:db8::1": false} {
		if got := public(netip.MustParseAddr(at)); got != want {
			t.Errorf("%s: %v", at, got)
		}
	}
}

func asked(t *testing.T, ask map[string]any) (out struct {
	Look    `json:"-"`
	State   `json:"-"`
	Trouble *Trouble `json:"trouble"`
}) {
	t.Helper()
	text, _ := json.Marshal(ask)
	said, err := Do(t.Context(), string(text))
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range []any{&out, &out.Look, &out.State} {
		if err := json.Unmarshal([]byte(said), one); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// From the first look to the end, with everything that the person types.
func TestFromTheCheckToTheHub(t *testing.T) {
	was := public
	public = func(netip.Addr) bool { return true }
	t.Cleanup(func() { public = was })
	s := newServer(t)
	extra, said, answer := "port80=nginx\n", "", "started\n"
	s.do = func(command, in string) (string, int) {
		switch {
		case command == "id -u":
			return "0\n", 0
		case strings.Contains(in, "Looks at a server"):
			return small + extra, 0
		case strings.Contains(in, "setsid nohup"):
			return answer, 0
		}
		return said, 0
	}
	access := map[string]any{"host": s.Host, "port": s.Port, "password": s.Password}
	looked := asked(t, map[string]any{"do": "look", "access": access})
	if !looked.Ready || looked.Look.Country.En != "Netherlands" || looked.Fingerprint == "" || looked.Started || looked.Hub != "" {
		t.Errorf("%+v", looked)
	}
	access["fingerprint"] = looked.Fingerprint
	wish := map[string]any{"phone": "+7 (900) 123-45-67", "password": "it's", "language": "ru", "name": "Мой $HOME `id`"}
	start := map[string]any{"do": "start", "access": access, "wish": wish}
	if got := asked(t, start); got.Trouble == nil || got.Trouble.ID != "password" {
		t.Errorf("%+v", got.Trouble)
	}
	wish["password"] = "p4ss$word`id`"
	agree := ""
	if got := asked(t, start); got.Started || got.Trouble != nil { // nginx: nobody has agreed
		t.Errorf("%+v", got)
	} else {
		for _, one := range got.Findings {
			agree += one.Agree
		}
	}
	wish["agreed"] = []string{"port80: Port 80 is taken: apache2"}
	if got := asked(t, start); got.Started { // that was about another program
		t.Errorf("%+v", got)
	}
	wish["agreed"] = []string{agree}
	if got := asked(t, start); !got.Started {
		t.Errorf("%+v", got)
	}
	sent := s.heard[len(s.heard)-1]
	answer = "running\n"
	if got := asked(t, start); got.Started || got.Trouble == nil || got.Trouble.ID != "running" {
		t.Errorf("%+v", got)
	}
	again := map[string]any{"do": "again", "access": access}
	if got := asked(t, again); got.Trouble == nil || got.Trouble.ID != "running" {
		t.Errorf("%+v", got.Trouble)
	}
	answer = "started\n"
	if got := asked(t, again); got.Trouble != nil {
		t.Errorf("%+v", got.Trouble)
	}
	if last := s.heard[len(s.heard)-1]; strings.Contains(last, "cat >'wish'") || strings.Contains(last, "cat >'secret'") || !strings.Contains(last, "cat >'work.sh'") {
		t.Error("the wish of the last time is not touched")
	}
	for _, one := range []string{"free='nginx'", "place=(--ip '127.0.0.1')", "phone='+79001234567'", "password='p4ss$word`id`'", "cat >'install.sh' <<'VPNHUB_END'", "cat >'Caddyfile.ip' <<'VPNHUB_END'",
		`"location":"Нидерланды"`, `"protos":["xray","awg"]`, "port=8443\n"} {
		if !strings.Contains(sent, one) {
			t.Errorf("no %s", one)
		}
	}
	if strings.Contains(sent, "\r") {
		t.Error("a script with the line ends of Windows")
	}
	if s.visits != 1 {
		t.Errorf("came in %d times", s.visits)
	}

	reachable := map[string]bool{}
	wasOpens, wasAnswers := opens, answers
	opens = func(_ context.Context, url string) bool { return reachable[url] }
	answers = func(_ context.Context, address string) bool { return reachable[address] }
	t.Cleanup(func() { opens, answers = wasOpens, wasAnswers })
	state := map[string]any{"do": "state", "access": access}
	const env = "url=https://203.0.113.7:8443\nkey=master\n"
	const all = "step=server run\nstep=server ok\nstep=docker run\nstep=docker ok\nstep=hub run\nstep=hub ok\nstep=https run\nstep=https ok\nstep=enter ok\nstep=vpn ok\nstep=xray ok\nstep=awg ok\n"
	short := func(got []Step) string {
		var out []string
		for _, one := range got {
			out = append(out, one.ID+":"+one.State)
		}
		return strings.Join(out, " ")
	}
	for _, one := range []struct {
		name, said, steps, trouble string
		open                       string
		done                       bool
	}{
		{"nothing", "", "", "nothing", "", false},
		{"waiting", "alive=1\nstep=server run\nstep=server wait\n==log\n", "server:run docker:wait hub:wait https:wait vpn:wait xray:wait awg:wait", "", "", false},
		{"cut off", "step=server ok\nstep=docker run\n==log\n", "server:ok docker:run hub:wait https:wait vpn:wait xray:wait awg:wait", "stopped", "", false},
		{"no Docker", "step=server ok\nstep=docker fail\n==log\nE: something\n", "server:ok docker:fail hub:wait https:wait vpn:wait xray:wait awg:wait", "docker", "", false},
		{"no space", "step=server ok\nstep=docker ok\nstep=hub fail\n==log\nwrite /x: no space left on device\n", "server:ok docker:ok hub:fail https:wait vpn:wait xray:wait awg:wait", "space", "", false},
		{"no images", "step=server ok\nstep=docker ok\nstep=hub fail\n==log\n[ .. ] Pulling the images…\ntoomanyrequests\n", "server:ok docker:ok hub:fail https:wait vpn:wait xray:wait awg:wait", "download", "", false},
		{"another administrator", env + "step=server ok\nstep=docker ok\nstep=hub ok\nstep=https ok\nstep=enter fail Неверный телефон\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:wait xray:wait awg:wait", "enter", "", false},
		{"it cannot come in", env + strings.Replace(all, "vpn ok\nstep=xray ok\nstep=awg ok", "vpn fail", 1) + "==log\n", "server:ok docker:ok hub:ok https:ok vpn:fail xray:wait awg:wait", "vpn", "", false},
		{"no VPN", env + strings.NewReplacer("xray ok", "xray fail Мало места", "awg ok", "awg fail").Replace(all) + "==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray:fail awg:fail", "protocol", "", false},
		{"ready", env + all + "step=end ok\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray:ok awg:ok", "", "https://203.0.113.7:8443/healthz", true},
		{"one VPN of two", env + strings.Replace(all, "awg ok", "awg fail", 1) + "step=end ok\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray:ok awg:fail", "", "https://203.0.113.7:8443/healthz", true},
		{"the other Xray", env + strings.Replace(all, "xray ok", "xray_xhttp ok", 1) + "step=end ok\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray_xhttp:ok awg:ok", "", "https://203.0.113.7:8443/healthz", true},
		{"the panel is closed", env + all + "step=end ok\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray:ok awg:ok", "port_panel", "", false},
		{"port 80 is closed", env + strings.Replace(all, "https ok", "https fail", 1) + "step=end fail\n==log\n", "server:ok docker:ok hub:ok https:fail vpn:ok xray:ok awg:ok", "port80", "", false},
		{"no certificate", env + strings.Replace(all, "https ok", "https fail", 1) + "step=end fail\n==log\n", "server:ok docker:ok hub:ok https:fail vpn:ok xray:ok awg:ok", "https", "127.0.0.1:80", false},
		{"it came later", env + strings.Replace(all, "https ok", "https fail", 1) + "step=end fail\n==log\n", "server:ok docker:ok hub:ok https:ok vpn:ok xray:ok awg:ok", "", "https://203.0.113.7:8443/healthz", true},
	} {
		said, reachable = one.said, map[string]bool{one.open: true}
		got := asked(t, state)
		trouble := ""
		if got.Trouble != nil {
			trouble = got.Trouble.ID
			if got.Trouble.Title.Ru == "" || got.Trouble.Text.En == "" {
				t.Errorf("%s: no words", one.name)
			}
		}
		if s := short(got.Steps); s != one.steps || trouble != one.trouble || got.Done != one.done || (got.Key != "") != one.done {
			t.Errorf("%s: %s, trouble %q, done %v, key %q", one.name, s, trouble, got.Done, got.Key)
		}
	}
}

func TestTheFilesAreThoseOfTheScript(t *testing.T) {
	for _, one := range []string{"scripts/install.sh", "compose/compose.yaml", "compose/caddy.compose.yaml", "compose/selfupdate.compose.yaml", "compose/Caddyfile", "compose/Caddyfile.ip"} {
		theirs, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", filepath.FromSlash(one)))
		if err != nil {
			t.Fatal(err)
		}
		ours, err := parcel.ReadFile("files/" + filepath.Base(one))
		if err != nil {
			t.Fatal(err)
		}
		if unix(ours) != unix(theirs) {
			t.Errorf("copy deploy/%s to app/core/setup/files", one)
		}
		if strings.Contains(string(ours), end) {
			t.Errorf("%s would not arrive in one piece", one)
		}
	}
}

func TestEveryTroubleHasWords(t *testing.T) {
	for name, one := range troubles {
		if one.Title.Ru == "" || one.Title.En == "" || one.Text.Ru == "" || one.Text.En == "" {
			t.Error(name)
		}
	}
}

func TestLetter(t *testing.T) {
	for name, one := range map[string]struct{ text, want string }{
		"BILLmanager with a panel": {`Информация о сервере
Тарифный план: KVM-SSD-1-PAR
Доменное имя: vm0000001.example.com
IP-адрес сервера: 203.0.113.10
Пользователь: root
Пароль: rootPass99
Обязательно смените пароль сервера после первого входа.

VMmanager 6 - внешняя панель управления сервером
Ссылка: https://panel.example.com
Пользователь: client@example.com
Пароль: panelPass11`, `{"host":"203.0.113.10","password":"rootPass99","user":"root"}`},
		"WHMCS": {"Your server has been activated!\n\nHostname: srv1.example.com\nMain IP: 203.0.113.7\nUsername: root\nRoot Password: s3cretPwd\nSSH Port: 2222\nLocation: Amsterdam, NL",
			`{"host":"203.0.113.7","password":"s3cretPwd","port":2222,"user":"root"}`},
		"on the next line":  {"IP Адрес\r\n198.51.100.3\r\nЛогин\r\nroot\r\nПароль\r\nXy12@abcd", `{"host":"198.51.100.3","password":"Xy12@abcd","user":"root"}`},
		"with a dash":       {"Логин — admin\nПароль — pa55word", `{"password":"pa55word","user":"admin"}`},
		"the panel first":   {"Доступ в панель управления\nЛогин: client123\nПароль: panelPass1\n\nДоступ к серверу по SSH\nIP: 203.0.113.5\nПользователь: root\nПароль: sshPass99", `{"host":"203.0.113.5","password":"sshPass99","user":"root"}`},
		"no label":          {"Ваш сервер 198.51.100.22 готов к работе", `{"host":"198.51.100.22"}`},
		"no server":         {"IP: 999.108.4.22\nПорт: 99999\nЗдравствуйте! Ваш платёж получен.", `{}`},
		"a remark":          {"IP: 203.0.113.55\nUsername: root\nPassword: q1W2e3r4 (change for security reasons is strongly recommended)", `{"host":"203.0.113.55","password":"q1W2e3r4","user":"root"}`},
		"an order":          {"Service ID: 428913\nIP: 1\nPort: 1 Gbps\nOS: Ubuntu 22.04", `{}`},
		"a label twice":     {"Пароль\nЛогин\nroot", `{"user":"root"}`},
		"a command":         {"Connect: ssh ubuntu@203.0.113.9 -p 2222", `{"host":"203.0.113.9","port":2222,"user":"ubuntu"}`},
		"only a name":       {"Host: vps1.example.com\nUser: root", `{"host":"vps1.example.com","user":"root"}`},
		"a remark at label": {"Логин (обычно root): root\nПароль root: aBc123", `{"password":"aBc123","user":"root"}`},
	} {
		got, _ := json.Marshal(Letter(one.text))
		if string(got) != one.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestTheNamesOfTheSteps(t *testing.T) {
	for _, one := range []string{"server", "docker", "hub", "https", "vpn", "xray", "xray_xhttp", "awg"} {
		if !slices.ContainsFunc(steps, func(step Step) bool { return step.ID == one }) {
			t.Error(one)
		}
	}
}

func TestTheHosters(t *testing.T) {
	said, err := Do(t.Context(), `{"do": "hosters"}`)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Hosters   []Hoster
		Countries map[string]Words
		Payments  []Payment
	}
	if err := json.Unmarshal([]byte(said), &got); err != nil || len(got.Hosters) < 500 {
		t.Fatal(err, len(got.Hosters))
	}
	ways := map[string]bool{}
	for _, one := range got.Payments {
		ways[one.ID] = one.Title.Ru != "" && one.Title.En != ""
	}
	for _, one := range got.Hosters {
		if one.Name == "" || !strings.HasPrefix(one.URL, "https://") || len(one.Countries) == 0 {
			t.Errorf("%+v", one)
		}
		for _, code := range one.Countries {
			if got.Countries[code].Ru == "" || got.Countries[code].En == "" {
				t.Errorf("%s: %s has no name", one.Name, code)
			}
		}
		for _, way := range one.Payments {
			if !ways[way] {
				t.Errorf("%s: %s has no name", one.Name, way)
			}
		}
	}
	some := Hosters("NL", "sbp", "ru_card")
	if len(some) == 0 || len(some) >= len(Hosters("NL")) || len(Hosters("NL")) >= len(Hosters("")) {
		t.Error("nothing is left out: ", len(some))
	}
}
