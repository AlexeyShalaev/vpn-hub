//go:build trial

package trial

import (
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// wire leads to a server of the trial. When it is cut, everything on it is lost without a word: that is how a server
// looks that has died or was blocked.
type wire struct {
	cut    atomic.Bool
	port   int
	refuse func() // the computer of the server is there, the server is not
}

func openWire(t *testing.T, network string, port int) *wire {
	t.Helper()
	w, server := &wire{}, net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if network == "udp4" {
		near, err := net.ListenPacket(network, "127.0.0.1:0")
		must(t, err)
		t.Cleanup(func() { near.Close() })
		w.port = near.LocalAddr().(*net.UDPAddr).Port
		go w.packets(near, server)
		return w
	}
	near, err := net.Listen(network, "127.0.0.1:0")
	must(t, err)
	w.refuse = func() { near.Close() }
	t.Cleanup(func() { near.Close() })
	w.port = near.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := near.Accept()
			if err != nil {
				return
			}
			go func() {
				far, err := net.Dial(network, server)
				if err != nil {
					conn.Close()
					return
				}
				go w.carry(far, conn)
				w.carry(conn, far)
			}()
		}
	}()
	return w
}

func (w *wire) carry(to, from net.Conn) {
	defer to.Close()
	_, _ = io.Copy(to, reader(func(data []byte) (int, error) {
		n, err := from.Read(data)
		for w.cut.Load() {
			time.Sleep(100 * time.Millisecond)
		}
		return n, err
	}))
}

type reader func([]byte) (int, error)

func (r reader) Read(data []byte) (int, error) { return r(data) }

func (w *wire) packets(near net.PacketConn, server string) {
	var clients sync.Map
	data := make([]byte, 2048)
	for {
		n, client, err := near.ReadFrom(data)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue // Windows tells here about a client that has gone
		}
		if w.cut.Load() {
			continue
		}
		far, known := clients.Load(client.String())
		if !known {
			conn, err := net.Dial("udp4", server)
			if err != nil {
				return
			}
			far = conn
			clients.Store(client.String(), conn)
			go func() {
				defer conn.Close()
				data := make([]byte, 2048)
				for {
					_ = conn.SetReadDeadline(time.Now().Add(5 * time.Minute))
					n, err := conn.Read(data)
					if err != nil {
						clients.Delete(client.String())
						return
					}
					if !w.cut.Load() {
						_, _ = near.WriteTo(data[:n], client)
					}
				}
			}()
		}
		_, _ = far.(net.Conn).Write(data[:n])
	}
}
