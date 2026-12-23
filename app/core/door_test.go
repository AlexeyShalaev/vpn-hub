//go:build !android

package core

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"testing"
)

func TestDoorAsksForThePassword(t *testing.T) {
	defer closeDoor()
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := busy.Addr().(*net.TCPAddr).Port
	moveDoor(Door{port, "long enough 1"})
	if got := doorState.Load(); got != "busy" {
		t.Error("the port of another program:", got)
	}
	_ = busy.Close()
	for _, weak := range []Door{{port, ""}, {port, "short"}, {80, "long enough 1"}} {
		if moveDoor(weak); door.open != nil {
			t.Error("opened with", weak)
		}
	}
	asked := Door{port, "long enough 1"}
	moveDoor(asked)
	first := door.open
	if first == nil || first.Address() != fmt.Sprint("127.0.0.1:", port) {
		t.Fatal("not open:", first, doorState.Load())
	}
	if moveDoor(asked); door.open != first {
		t.Error("opened again without a need")
	}
	for _, user := range []*url.Userinfo{nil, url.UserPassword(DoorUser, "long enough 2"), url.UserPassword("", "")} {
		client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", User: user, Host: first.Address()})}}
		answer, err := client.Get("http://192.0.2.1/")
		if err != nil {
			t.Error(user, err)
			continue
		}
		_ = answer.Body.Close()
		if answer.StatusCode != http.StatusProxyAuthRequired && answer.StatusCode != http.StatusForbidden {
			t.Error(user, answer.Status)
		}
	}
	moveDoor(Door{})
	if _, err := net.Dial("tcp4", fmt.Sprint("127.0.0.1:", port)); err == nil || doorState.Load() != "" {
		t.Error("still open:", doorState.Load())
	}
}
