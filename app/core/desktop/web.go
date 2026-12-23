package desktop

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const answerLimit = 4 << 20

type webRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Follow  bool              `json:"follow"` // redirects; never with a password or a token
}

// web makes a request for the window. Flutter knows only the certificate authorities that this Windows has
// already met, while Windows itself loads the others when they are needed.
func web(args json.RawMessage) (any, error) {
	var ask webRequest
	if err := json.Unmarshal(args, &ask); err != nil {
		return nil, err
	}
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
		return nil, errors.New("certificate")
	}
	if err != nil {
		return nil, errors.New("offline")
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
	if err != nil {
		return nil, errors.New("offline")
	}
	return map[string]any{"code": answer.StatusCode, "body": strings.ToValidUTF8(string(body), "\uFFFD")}, nil
}
