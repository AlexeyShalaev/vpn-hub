//go:build trial

// The way out of the VPN server of the trial. "No internet without the VPN" stops a server on the same computer too, and
// lets another VPN through. So this program is built as "openvpn", see lock_test.go.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

func main() {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(listener.Addr())
	// when the app does not take this program for another VPN, its connections come back here without end
	free := make(chan struct{}, 200)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		select {
		case free <- struct{}{}:
		default:
			fmt.Fprintln(os.Stderr, "too many connections, do they go in a circle?")
			conn.Close()
			continue
		}
		go func() {
			defer func() { conn.Close(); <-free }()
			in := bufio.NewReader(conn)
			target, _ := in.ReadString('\n')
			out, err := dial(strings.TrimSpace(target))
			if err != nil {
				return
			}
			defer out.Close()
			_, _ = conn.Write([]byte{'+'})
			go func() {
				_, _ = io.Copy(out, in)
				out.Close()
			}()
			_, _ = io.Copy(conn, out)
		}()
	}
}

// dial goes to no bare address, and to the sites of the trial only by the address that the app has given it. The app takes
// this program for another VPN and a real address for its server, and keeps the way there open for every program. Such an
// address may come from the memory of the system, right after a crash of the service.
func dial(target string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) != nil {
		return nil, fmt.Errorf("%s has no name", target)
	}
	found, err := net.LookupHost(host)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(host, "example.") && !strings.HasPrefix(found[0], "198.18.") {
		return nil, fmt.Errorf("%s has a real address here", host)
	}
	return net.DialTimeout("tcp4", net.JoinHostPort(found[0], port), 5*time.Second)
}
