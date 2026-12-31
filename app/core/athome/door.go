package athome

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// link lets the owner into the panel. It works once and for a minute, so it may be shown to a browser.
func (h *Home) link(to string) (string, error) {
	if h.State().Stage != "ready" {
		return "", trouble("off", "")
	}
	s, err := h.settings()
	if err != nil {
		return "", known(err, "secrets")
	}
	if !strings.HasPrefix(to, "/") {
		to = "/"
	}
	until, nonce := fmt.Sprint(time.Now().Add(time.Minute).Unix()), secret()
	sign := hmac.New(sha256.New, []byte(s.Entry))
	_, _ = fmt.Fprintf(sign, "%s\n%s\n%s", until, nonce, to)
	words := url.Values{"until": {until}, "nonce": {nonce}, "to": {to}, "sign": {hex.EncodeToString(sign.Sum(nil))}}
	return h.url(s) + "/api/v1/auth/entry?" + words.Encode(), nil
}

// enter gives the address of the hub and the cookie of its owner.
func (h *Home) enter(ctx context.Context, again bool, language string) (string, string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	link, err := h.link("/")
	if err != nil {
		return "", "", err
	}
	place, _, _ := strings.Cut(link, "/api/")
	if h.cookie != "" && !again {
		return place, h.cookie, nil
	}
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", "", err
	}
	ask.Header.Set("Accept-Language", language)
	answer, err := local.Do(ask)
	if err != nil {
		return "", "", trouble("off", err.Error())
	}
	_ = answer.Body.Close()
	for _, one := range answer.Cookies() {
		if one.Value != "" {
			h.cookie = one.Name + "=" + one.Value
			return place, h.cookie, nil
		}
	}
	return "", "", errors.New("the hub on this computer does not let us in")
}

// Answer is what the hub has said.
type Answer struct {
	Code int             `json:"code"`
	Body json.RawMessage `json:"body"`
}

// ask sends a request to the hub in the name of its owner. An answer that is not JSON comes as a text.
func (h *Home) ask(ctx context.Context, method, path string, body json.RawMessage, language string) (Answer, error) {
	answer, err := h.send(ctx, method, path, body, "application/json", language)
	if err == nil && !json.Valid(answer.Body) { // a file or nothing
		answer.Body, _ = json.Marshal(string(answer.Body))
	}
	return answer, err
}

// send is for everything that is not JSON.
func (h *Home) send(ctx context.Context, method, path string, body []byte, kind, language string) (Answer, error) {
	if !strings.HasPrefix(path, "/") {
		return Answer{}, errors.New("not a path: " + path)
	}
	for again := false; ; again = true {
		place, cookie, err := h.enter(ctx, again, language)
		if err != nil {
			return Answer{}, err
		}
		ask, err := http.NewRequestWithContext(ctx, method, place+"/api/v1"+path, bytes.NewReader(body))
		if err != nil {
			return Answer{}, err
		}
		ask.Header = http.Header{
			"Content-Type": {kind}, "X-Requested-With": {"vpnhub-app"}, "Accept-Language": {language}, "Cookie": {cookie},
		}
		answer, err := local.Do(ask)
		if err != nil {
			return Answer{}, trouble("off", err.Error())
		}
		text, err := io.ReadAll(io.LimitReader(answer.Body, longestCopy))
		_ = answer.Body.Close()
		if err != nil {
			return Answer{}, err
		}
		if answer.StatusCode == http.StatusUnauthorized && !again { // the hub has been restored, or the time is over
			continue
		}
		return Answer{answer.StatusCode, text}, nil
	}
}
