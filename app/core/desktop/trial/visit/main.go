//go:build linux

// Opens a page like curl does: Android has none. It prints the code of the answer and the address it came from.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"syscall"
	"time"
)

// intoTheInterface sends into $BIND whatever Android thinks of it, like an app that looks for the address of the VPN.
func intoTheInterface(_, _ string, c syscall.RawConn) (err error) {
	if name := os.Getenv("BIND"); name != "" {
		_ = c.Control(func(fd uintptr) { err = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, 25, name) }) // SO_BINDTODEVICE
	}
	return err
}

func main() {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: intoTheInterface, Resolver: &net.Resolver{PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var any net.Dialer
			return any.DialContext(ctx, "udp4", "8.8.8.8:53") // the VPN answers instead when it is on
		}}}
	wait := 12 * time.Second
	if len(os.Args) > 2 {
		wait = 3 * time.Minute // an emulated phone is slow
	}
	client := http.Client{Timeout: wait, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", address)
		}}}
	address := ""
	opened := 0
	trace := &httptrace.ClientTrace{GotConn: func(got httptrace.GotConnInfo) {
		if !got.Reused {
			opened++
		}
		address, _, _ = net.SplitHostPort(got.Conn.RemoteAddr().String())
	}}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace), http.MethodGet, os.Args[1], nil)
	if err != nil {
		panic(err)
	}
	answer, err := client.Do(request)
	if err != nil {
		fmt.Println("000", address, err)
		return
	}
	fmt.Println(answer.StatusCode, address)
	if len(os.Args) < 3 {
		return
	}
	switch os.Args[2] {
	case "stay": // connected for a while
		time.Sleep(5 * time.Second)
	case "talk": // one connection for twenty seconds, like a call
		for end := time.Now().Add(20 * time.Second); err == nil && time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
			if _, err = io.Copy(io.Discard, answer.Body); err == nil {
				answer, err = client.Do(request)
			}
		}
		fmt.Println("connections:", opened, err)
	case "slow": // for a minute
		n := int64(0)
		for {
			more, err := io.CopyN(io.Discard, answer.Body, 1<<20)
			if n += more; err != nil {
				if err == io.EOF {
					err = nil
				}
				fmt.Printf("%d MB %v\n", n>>20, err)
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
	case "load":
		started := time.Now()
		n, err := io.Copy(io.Discard, answer.Body)
		fmt.Printf("%.0f Mbit/s %v\n", float64(n)*8/1e6/time.Since(started).Seconds(), err)
	}
}
