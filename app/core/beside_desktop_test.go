//go:build !android

package core

import (
	"fmt"
	"testing"
)

func TestListedPeers(t *testing.T) {
	const answer = "wg0\tkey=\t203.0.113.7:51820\nwg0\tother=\t(none)\nwg1\tkey=\t[2001:db8::1]:51820\nwg1\tthird=\t203.0.113.7:51820\n"
	if got := fmt.Sprint(listedPeers(answer)); got != "[203.0.113.7:51820 [2001:db8::1]:51820]" {
		t.Error(got)
	}
	if got := listedPeers(""); len(got) > 0 {
		t.Error(got)
	}
}
