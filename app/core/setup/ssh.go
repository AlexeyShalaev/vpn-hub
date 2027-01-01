package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Access is how to come in. It stays in the memory of the app: nothing here writes it down or logs it.
type Access struct {
	Host, User, Password string
	Port                 int
	Key, Passphrase      string // the text of a private key
	Fingerprint          string // of the server, from the first look; empty means that it is not known yet
}

const patience = 20 * time.Second

var silence = 10 * time.Second // of a server that is asked for a sign of life

// line is an open connection to the server.
type line struct {
	client      *ssh.Client
	fingerprint string
	at          netip.Addr // where the server really is, for the certificate and for the VPN
	access      Access
	root        string // the command that gives the rights of an administrator, empty for root
	ask         bool   // that command waits for the password
}

// usual fills in what the person has left out.
func (a Access) usual() Access {
	a.Host, a.User = strings.TrimSpace(a.Host), strings.TrimSpace(a.User)
	if a.Port == 0 {
		a.Port = 22
	}
	if a.User == "" {
		a.User = "root"
	}
	return a
}

func open(ctx context.Context, a Access) (*line, error) {
	a = a.usual()
	if a.Host == "" || a.Port < 1 || a.Port > 65535 {
		return nil, trouble("no_answer", "")
	}
	l := &line{access: a}
	config := &ssh.ClientConfig{User: a.User, Timeout: patience, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		l.fingerprint = ssh.FingerprintSHA256(key)
		if a.Fingerprint != "" && a.Fingerprint != l.fingerprint {
			return errStranger
		}
		return nil
	}}
	if strings.TrimSpace(a.Key) != "" {
		key, err := readKey(a.Key, a.Passphrase)
		if err != nil {
			return nil, err
		}
		config.Auth = append(config.Auth, ssh.PublicKeys(key))
	}
	if a.Password != "" {
		config.Auth = append(config.Auth, ssh.Password(a.Password), ssh.KeyboardInteractive(func(_, _ string, questions []string, echo []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				if !echo[i] {
					answers[i] = a.Password
				}
			}
			return answers, nil
		}))
	}

	conn, err := (&net.Dialer{Timeout: patience}).DialContext(ctx, "tcp", net.JoinHostPort(a.Host, strconv.Itoa(a.Port)))
	if err != nil {
		return nil, trouble("no_answer", err.Error())
	}
	if there, err := netip.ParseAddrPort(conn.RemoteAddr().String()); err == nil {
		l.at = there.Addr().Unmap()
	}
	_ = conn.SetDeadline(time.Now().Add(patience)) // a server that accepts and then says nothing
	c, channels, requests, err := ssh.NewClientConn(conn, a.Host, config)
	if err != nil {
		_ = conn.Close()
		return nil, whyNot(err, l.fingerprint != "", a)
	}
	_ = conn.SetDeadline(time.Time{})
	l.client = ssh.NewClient(c, channels, requests)
	return l, nil
}

var errStranger = errors.New("another key")

func whyNot(err error, greeted bool, a Access) error {
	switch {
	case errors.Is(err, errStranger):
		return trouble("stranger", "")
	case !greeted:
		return trouble("no_ssh", err.Error())
	case strings.Contains(err.Error(), "unable to authenticate") && a.Password == "":
		return trouble("wrong_key", "")
	case strings.Contains(err.Error(), "unable to authenticate") && !strings.Contains(err.Error(), "password") && !strings.Contains(err.Error(), "keyboard-interactive"):
		return trouble("only_key", "")
	case strings.Contains(err.Error(), "unable to authenticate"):
		return trouble("wrong_password", "")
	}
	return trouble("no_ssh", err.Error())
}

var keyText = regexp.MustCompile(`(?s)(-----BEGIN [A-Z ]*PRIVATE KEY-----)(.*?)(-----END [A-Z ]*PRIVATE KEY-----)`)

// whole puts back the line breaks of a key that has come through a messenger or a field of one line.
func whole(text string) string {
	part := keyText.FindStringSubmatch(text)
	if part == nil || strings.Contains(part[2], ":") { // an old form with headers, and they are lines too
		return text
	}
	body := strings.Join(strings.Fields(part[2]), "")
	lines := []string{part[1]}
	for ; len(body) > 64; body = body[64:] {
		lines = append(lines, body[:64])
	}
	return strings.Join(append(lines, body, part[3]), "\n")
}

func readKey(text, passphrase string) (ssh.Signer, error) {
	text = whole(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))) + "\n"
	key, err := ssh.ParsePrivateKey([]byte(text))
	if missing := (*ssh.PassphraseMissingError)(nil); errors.As(err, &missing) {
		if passphrase == "" {
			return nil, trouble("key_locked", "")
		}
		if key, err = ssh.ParsePrivateKeyWithPassphrase([]byte(text), []byte(passphrase)); err != nil {
			return nil, trouble("wrong_passphrase", "")
		}
	}
	switch {
	case strings.HasPrefix(text, "PuTTY-User-Key-File"):
		return nil, trouble("key_putty", "")
	case err != nil:
		return nil, trouble("bad_key", "")
	}
	return key, nil
}

func (l *line) close() { _ = l.client.Close() }

// alive asks the server for a sign of life. When the network has gone, nobody else would tell for a quarter of an hour.
func (l *line) alive() bool {
	over := time.AfterFunc(silence, l.close)
	_, _, err := l.client.SendRequest("keepalive@openssh.com", true, nil)
	return over.Stop() && err == nil
}

// what sshd says instead of running a command when the password has to be changed first
var expired = []string{"Password change required but no TTY available", "You are required to change your password immediately", "Account or password is expired"}

// raw runs a command as the person who has come in.
func (l *line) raw(ctx context.Context, command string, in io.Reader) (string, error) {
	over := context.AfterFunc(ctx, l.close)
	defer over()
	session, err := l.client.NewSession()
	if err != nil {
		return "", trouble("lost", err.Error())
	}
	defer session.Close()
	var out, wrong bytes.Buffer
	session.Stdin, session.Stdout, session.Stderr = in, &out, &wrong
	err = session.Run(command)
	said := out.String()
	if all := said + wrong.String(); slices.ContainsFunc(expired, func(one string) bool { return strings.Contains(all, one) }) {
		return "", trouble("password_expired", "")
	}
	if ended := (*ssh.ExitError)(nil); errors.As(err, &ended) {
		return said, fmt.Errorf("exit %d: %s", ended.ExitStatus(), last(wrong.String()))
	} else if err != nil {
		return said, trouble("lost", err.Error())
	}
	return said, nil
}

// rise finds out how to get the rights of an administrator.
func (l *line) rise(ctx context.Context) error {
	who, err := l.raw(ctx, "id -u", nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(who) == "0" {
		return nil
	}
	if _, err := l.raw(ctx, "sudo -k -n true", nil); err == nil {
		l.root = "sudo -n "
		return nil
	} else if inTrouble(err) {
		return err
	}
	l.root, l.ask = "sudo -k -S -p '' ", true
	if l.access.Password == "" {
		return trouble("no_root", "")
	}
	if said, err := l.script(ctx, "id -u"); inTrouble(err) {
		return err
	} else if err != nil || strings.TrimSpace(said) != "0" {
		return trouble("no_root", "")
	}
	return nil
}

// script runs a script of the shell with all rights. It goes over the standard input, so nothing of it is seen in the
// list of programs.
func (l *line) script(ctx context.Context, text string) (string, error) {
	if !l.ask {
		return l.raw(ctx, l.root+"sh -s", strings.NewReader(text))
	}
	return l.raw(ctx, l.root+"sh -c "+quoted(afterMark), strings.NewReader(l.access.Password+"\n"+mark+"\n"+text))
}

// sudo reads the password only when it wants one, and the installation itself may tell it to stop asking. A password that
// is left over must not reach the shell: it would be run as a command.
const (
	mark      = "VPNHUB_GO"
	untilMark = `while read -r one && [ "$one" != ` + mark + ` ]; do :; done; `
	afterMark = untilMark + `exec sh -s`
)

var question, old, shell = regexp.MustCompile(`(?i)password:\s*$`), regexp.MustCompile(`(?i)current|old`), regexp.MustCompile(`[$#>] $`)

// renew answers the questions of passwd, which a new server asks once instead of letting anybody in. What it says differs
// between systems, so whether the new password works is found out by coming in with it.
func (l *line) renew(ctx context.Context, fresh string) error {
	session, err := l.client.NewSession()
	if err != nil {
		return trouble("lost", err.Error())
	}
	defer session.Close()
	_ = session.Setenv("LC_ALL", "C")
	in, err := session.StdinPipe()
	if err != nil {
		return err
	}
	out, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err := session.RequestPty("dumb", 24, 200, ssh.TerminalModes{ssh.ECHO: 0}); err != nil {
		return trouble("lost", err.Error())
	}
	if err := session.Shell(); err != nil {
		return trouble("lost", err.Error())
	}
	ctx, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	over := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer over()
	asked, part := "", make([]byte, 1024)
	for {
		n, err := out.Read(part)
		asked += string(part[:n])
		if question.MatchString(asked) {
			answer := fresh
			if old.MatchString(last(asked)) {
				answer = l.access.Password
			}
			if _, err := io.WriteString(in, answer+"\n"); err != nil {
				return nil
			}
			asked = ""
		} else if shell.MatchString(asked) {
			return nil // a shell and not passwd: a password must not land there
		}
		if err != nil {
			return nil
		}
	}
}

// last is the last line with words.
func last(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// quoted is a word for the shell that stands for itself.
func quoted(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }
