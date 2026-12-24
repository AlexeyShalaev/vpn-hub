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
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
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
