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
			out, err := net.DialTimeout("tcp4", strings.TrimSpace(target), 5*time.Second)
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
