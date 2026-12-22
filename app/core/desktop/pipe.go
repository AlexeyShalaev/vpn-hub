package desktop

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"sync"
)

type request struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args"`
}

type response struct {
	ID     int    `json:"id"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

const lineLimit = 8 << 20

var errUnexpected = errors.New("unexpected error")

// Serve answers requests, one JSON object per line, until the listener is closed.
func (v *VPN) Serve(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			answer(conn, conn, v.Handle)
		}()
	}
}

// answer runs every request in its own goroutine: checking a connection takes seconds, and the switch must
// not wait for it.
func answer(in io.Reader, out io.Writer, handle func(string, json.RawMessage) (any, error)) {
	var writing sync.Mutex
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 64<<10), lineLimit)
	slots := make(chan struct{}, 32)
	var running sync.WaitGroup
	defer running.Wait() // the last requests are answered too
	for lines.Scan() {
		var ask request
		if err := json.Unmarshal(lines.Bytes(), &ask); err != nil {
			log.Printf("not a request: %v", err)
			return
		}
		slots <- struct{}{}
		running.Go(func() {
			defer func() { <-slots }()
			reply := response{ID: ask.ID}
			result, err := safely(handle, ask)
			if err != nil {
				reply.Error = err.Error()
			} else {
				reply.Result = result
			}
			text, _ := json.Marshal(reply)
			writing.Lock()
			defer writing.Unlock()
			_, _ = out.Write(append(text, '\n'))
		})
	}
}

func safely(handle func(string, json.RawMessage) (any, error), ask request) (result any, err error) {
	defer func() {
		if e := recover(); e != nil {
			log.Printf("%s: %v", ask.Method, e)
			err = errUnexpected
		}
	}()
	return handle(ask.Method, ask.Args)
}
