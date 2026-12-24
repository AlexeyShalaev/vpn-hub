package client

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const answerLimit = 4 << 20

// WebRequest is a request that a program makes for its person.
type WebRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Follow  bool              `json:"follow"` // redirects; never with a password or a token
}

// WebAnswer is what came back.
type WebAnswer struct {
	Code int    `json:"code"`
	Body string `json:"body"`
}

// What went wrong with a request.
var (
	ErrCertificate = errors.New("certificate")
	ErrOffline     = errors.New("offline")
)

// Web makes a request, for the window too. Flutter knows only the certificate authorities that this Windows has
// already met, while Windows itself loads the others when they are needed.
func Web(ask WebRequest) (*WebAnswer, error) {
	request, err := http.NewRequest(ask.Method, ask.URL, strings.NewReader(ask.Body))
	if err != nil {
		return nil, err
	}
	for name, value := range ask.Headers {
		request.Header.Set(name, value)
	}
	client := http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 15 * time.Second, DisableKeepAlives: true,
	}}
	if !ask.Follow {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	answer, err := client.Do(request)
	if bad := new(tls.CertificateVerificationError); errors.As(err, &bad) {
		return nil, ErrCertificate
	}
	if err != nil {
		return nil, ErrOffline
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
	if err != nil {
		return nil, ErrOffline
	}
	return &WebAnswer{answer.StatusCode, strings.ToValidUTF8(string(body), "\uFFFD")}, nil
}
