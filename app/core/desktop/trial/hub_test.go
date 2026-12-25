//go:build trial

package trial

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeHub answers like a hub with one server and one invitation. Its certificate comes from an authority that
// the computer is told to trust.
type fakeHub struct {
	*httptest.Server
	revoked atomic.Bool
	more    atomic.Value // text of further servers for the profile
	lists   atomic.Value // map[string]packedList, nil as from a hub that knows nothing about lists
	port    atomic.Value // the new port of the first server, empty while it stands where it stood
	words   atomic.Value // what the app has said last about the servers, see core/reach.go
	asked   atomic.Value // the last request for help, as it came
	help    atomic.Value // the same with the answer of the owner, as the profile tells it; empty when there is none
	heard   atomic.Bool  // the app has seen the answer
	waits   atomic.Bool  // it keeps the answer for a television, as hubs since 0.27 do
	said    sync.Map     // what stands for the secret of such a television, and whether the person said yes
}

type packedList struct {
	Digest string `json:"digest"`
	Count  int    `json:"count"`
	At     int64  `json:"at"`
	text   []byte
}

// offer gives lists of ads and fraud from now on. Each one is as long as a real one is.
func (h *fakeHub) offer(t *testing.T, lists map[string][]string) {
	t.Helper()
	packed := map[string]packedList{}
	for list, names := range lists {
		var text bytes.Buffer
		zip := gzip.NewWriter(&text)
		for i := range 150_000 {
			sum := sha256.Sum256(fmt.Append(nil, list, i))
			_, _ = fmt.Fprintf(zip, "%x.example\n", sum[:6])
		}
		_, _ = io.WriteString(zip, strings.Join(names, "\n")+"\n")
		must(t, zip.Close())
		sum := sha256.Sum256(text.Bytes())
		packed[list] = packedList{hex.EncodeToString(sum[:16]), 150_000 + len(names), time.Now().Unix(), text.Bytes()}
	}
	h.lists.Store(packed)
}

// connectPage stands for the page where a person signs in. The code is what the app has shown of its secret, so the
// hub can check the secret without remembering anything.
const connectPage = `<!doctype html><meta name="viewport" content="width=device-width"><title>Hub</title>
<button style="font-size: 2em" onclick="this.textContent = 'Going back'; location.href = 'vpnhub://signin?url=' + encodeURIComponent(location.origin) +
 '&code=' + new URLSearchParams(location.hash.slice(1)).get('challenge')">Allow this phone</button>`

// openHub starts a hub whose only server is vpnHost:vpnPort.
func openHub(t *testing.T, vpnHost, vpnPort string) *fakeHub {
	t.Helper()
	hub := &fakeHub{}
	routes := http.NewServeMux()
	say := func(pattern, text string) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	routes.HandleFunc("GET /api/v1/client/info", func(w http.ResponseWriter, _ *http.Request) {
		more := ""
		if hub.waits.Load() {
			more = `, "waiting"`
		}
		_, _ = fmt.Fprintf(w, `{"app": "vpn-hub", "api": 1, "login": ["code", "password", "browser"%s]}`, more)
	})
	say("GET /connect", connectPage)
	say("POST /api/v1/client/pair/preview", `{"userName": "Мама", "deviceName": "Ноутбук мамы"}`)
	routes.HandleFunc("POST /api/v1/client/pair", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Code, Verifier string }
		_ = json.NewDecoder(r.Body).Decode(&ask)
		sum := sha256.Sum256([]byte(ask.Verifier))
		if ask.Code != "ABCD2345" && ask.Code != base64.RawURLEncoding.EncodeToString(sum[:]) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code": "UNAUTHORIZED", "message": "a code of another app"}`)
			return
		}
		_, _ = io.WriteString(w, `{"token": "token-of-the-invitation"}`)
	})
	routes.HandleFunc("POST /api/v1/client/pair/waiting", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Verifier string }
		_ = json.NewDecoder(r.Body).Decode(&ask)
		sum := sha256.Sum256([]byte(ask.Verifier))
		challenge := base64.RawURLEncoding.EncodeToString(sum[:])
		if _, ok := hub.said.LoadAndDelete(challenge); ok {
			_, _ = fmt.Fprintf(w, `{"code": %q}`, challenge)
			return
		}
		_, _ = io.WriteString(w, `{"code": null}`)
	})
	routes.HandleFunc("GET /api/v1/client/profile", func(w http.ResponseWriter, r *http.Request) {
		hub.words.Store(r.Header.Get("X-Reach"))
		if hub.revoked.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code": "UNAUTHORIZED"}`)
			return
		}
		more, _ := hub.more.Load().(string)
		lists := ""
		if offered, _ := hub.lists.Load().(map[string]packedList); offered != nil {
			text, _ := json.Marshal(offered)
			lists = `, "lists": ` + string(text)
		}
		help, _ := hub.help.Load().(string)
		port, _ := hub.port.Load().(string)
		_, _ = fmt.Fprintf(w, `{"schema": 1, "revision": "r%d%s", "device": {"id": "d1", "name": "Ноутбук мамы"}, "directSites": [], "servers": [
			{"id": "s1", "name": "Амстердам", "location": "Нидерланды", "state": "ready", "usage": {"used": 0, "limit": null}, "connections": [
			{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": %q, "port": %s,
			 "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}%s]%s, "help": {"request": %s}}`, len(more), port, vpnHost, cmp.Or(port, vpnPort), password, more, lists, cmp.Or(help, "null"))
		hub.heard.Store(strings.Contains(help, "Возьми"))
	})
	routes.HandleFunc("POST /api/v1/client/help", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		hub.asked.Store(string(text))
		hub.help.Store(helpWith("null"))
		_, _ = fmt.Fprintf(w, `{"request": %s}`, helpWith("null"))
	})
	routes.HandleFunc("DELETE /api/v1/client/help", func(w http.ResponseWriter, _ *http.Request) {
		hub.help.Store("")
		_, _ = io.WriteString(w, `{"ok": true}`)
	})
	routes.HandleFunc("GET /api/v1/client/lists/{list}", func(w http.ResponseWriter, r *http.Request) {
		offered, _ := hub.lists.Load().(map[string]packedList)
		list, ok := offered[r.PathValue("list")]
		if !ok || r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		_, _ = w.Write(list.text)
	})

	if file := os.Getenv("APK"); file != "" { // the trial of a phone, which cannot reach GitHub, see app-android.yml
		say("GET /api/v1/client/files/app.json", `{"android": "99.0.0"}`)
		routes.HandleFunc("GET /api/v1/client/files/vpn-hub.apk", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, file) })
	}

	authority, authorityKey := certificate(t, "VPN Hub trial", nil, nil)
	leaf, leafKey := certificate(t, "127.0.0.1", authority, authorityKey)
	file := filepath.Join(t.TempDir(), "authority.crt")
	must(t, os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: authority.Raw}), 0o644))
	if os.Getenv("PLAIN_HUB") != "" || !trust(t, file) { // the service takes http too, the window does not
		hub.Server = httptest.NewServer(routes)
		t.Cleanup(hub.Close)
		return hub
	}
	hub.Server = httptest.NewUnstartedServer(routes)
	hub.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw, authority.Raw}, PrivateKey: leafKey}}}
	hub.StartTLS()
	t.Cleanup(hub.Close)
	return hub
}

// secondServer is the text that the hub adds to the profile.
func secondServer(t *testing.T, connections map[string]map[string]any) string {
	t.Helper()
	list := []any{}
	for proto, core := range connections {
		list = append(list, map[string]any{"proto": proto, "state": "ready", "core": core})
	}
	text, err := json.Marshal(map[string]any{
		"id": "s2", "name": "Лондон", "location": "Великобритания", "state": "ready",
		"usage": map[string]any{"used": 0, "limit": nil}, "connections": list,
	})
	must(t, err)
	return "," + string(text)
}

// shadowsocks is a server of the profile with one connection.
func shadowsocks(id, name, host, port string) string {
	return fmt.Sprintf(`, {"id": %q, "name": %q, "location": "", "state": "ready", "usage": {"used": 0, "limit": null}, "connections": [{"proto": "outline",
		"state": "ready", "core": {"type": "ss", "server": %q, "port": %s, "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`,
		id, name, host, port, password)
}

func certificate(t *testing.T, name string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	must(t, err)
	draft := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour), BasicConstraintsValid: true,
	}
	if parent == nil {
		draft.IsCA, draft.KeyUsage = true, x509.KeyUsageCertSign
		parent, parentKey = draft, key
	} else {
		draft.IPAddresses, draft.KeyUsage = []net.IP{net.ParseIP(name)}, x509.KeyUsageDigitalSignature
		draft.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	}
	text, err := x509.CreateCertificate(rand.Reader, draft, parent, &key.PublicKey, parentKey)
	must(t, err)
	made, err := x509.ParseCertificate(text)
	must(t, err)
	return made, key
}
