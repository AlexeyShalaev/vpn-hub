//go:build trial

package trial

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// speedSite exists only on the VPN servers of the trial: they give and take as fast as they can, so nothing but the
// app itself sets the speed.
const speedSite, speedSize = "speed.example.com", 200 << 20

func speed(conn net.Conn) {
	reader := bufio.NewReaderSize(conn, 64<<10)
	request, err := http.ReadRequest(reader)
	for err == nil && request.URL.Path == "/talk" { // one word after another
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\n.")
		request, err = http.ReadRequest(reader)
	}
	if err != nil {
		return
	}
	if request.Method == http.MethodPut {
		_, _ = io.Copy(io.Discard, request.Body)
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", speedSize)
	part := bytes.Repeat([]byte{7}, 256<<10)
	for range speedSize / len(part) {
		if request.URL.Path == "/slow" { // for twenty seconds
			time.Sleep(25 * time.Millisecond)
		}
		if _, err := conn.Write(part); err != nil {
			return
		}
	}
}
