package core

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestConnections(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg, err := parse(t.TempDir(), profile)
	if err != nil {
		t.Fatal(err)
	}
	connect := func(kind C.Type, host string) C.Conn {
		meta := &C.Metadata{NetWork: C.TCP, Type: kind}
		if err := meta.SetRemoteAddr(listener.Addr()); err != nil {
			t.Fatal(err)
		}
		conn, err := cfg.Proxies["DIRECT"].DialContext(context.Background(), meta)
		if err != nil {
			t.Fatal(err)
		}
		meta.SniffHost = host
		return statistic.NewTCPTracker(conn, statistic.DefaultManager, meta, nil, 5, 7, false)
	}
	opened := []C.Conn{connect(C.TUN, "cdn.shop.example.co.uk"), connect(C.TUN, ""), connect(C.INNER, "www.gstatic.com")}
	var got []open
	if err := json.Unmarshal([]byte(Connections()), &got); err != nil {
		t.Fatal(err)
	}
	sites := map[string]open{}
	for _, one := range got {
		sites[one.Site] = one
	}
	if one := sites["example.co.uk"]; len(got) != 2 || one.Way != "DIRECT" || one.Bytes != 12 || one.ID == "" {
		t.Error(got)
	}
	if _, ok := sites["127.0.0.1"]; !ok {
		t.Error("no address without a name:", got)
	}
	for _, conn := range opened {
		conn.Close()
	}
	if text := Connections(); strings.TrimSpace(text) != "[]" {
		t.Error("remembered:", text)
	}
}
