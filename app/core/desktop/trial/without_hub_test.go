//go:build trial

package trial

import "encoding/base64"

// ownKey is what somebody sends to a person who has no hub: the key of the server of the trial.
func ownKey(address string) string {
	return "ss://" + base64.RawURLEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:"+password)) + "@" + address
}
