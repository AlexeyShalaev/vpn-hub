package desktop

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
)

// Bridge connects the window with the service: the window starts this program and talks to it over the
// standard input and output. What must happen on behalf of the person (their programs, their browser) is
// done here and not by the service, which has all rights.
func Bridge(in io.Reader, out io.Writer) {
	var line link
	answer(in, out, func(method string, args json.RawMessage) (any, error) {
		if method == "web" {
			return web(args)
		}
		if result, done, err := asPerson(method, args); done {
			return result, err
		}
		return line.ask(method, args)
	})
}

// link is the connection to the service. It is opened again after the service was restarted.
type link struct {
	mu      sync.Mutex
	conn    net.Conn
	next    int
	waiting map[int]chan response
}

var errNoService = errors.New("no service")

func (l *link) ask(method string, args json.RawMessage) (any, error) {
	reply := make(chan response, 1)
	l.mu.Lock()
	if l.conn == nil {
		conn, err := dial()
		if err != nil {
			l.mu.Unlock()
			return nil, errNoService
		}
		l.conn, l.waiting = conn, map[int]chan response{}
		go l.listen(conn)
	}
	l.next++
	id := l.next
	l.waiting[id] = reply
	text, err := json.Marshal(request{ID: id, Method: method, Args: args})
	if err == nil {
		_, err = l.conn.Write(append(text, '\n'))
	}
	if err != nil {
		l.conn.Close() // listen answers everybody who waits
	}
	l.mu.Unlock()
	got, ok := <-reply
	if !ok {
		return nil, errNoService
	}
	if got.Error != "" {
		return nil, errors.New(got.Error)
	}
	return got.Result, nil
}

func (l *link) listen(conn net.Conn) {
	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 64<<10), lineLimit)
	for lines.Scan() {
		var got response
		if json.Unmarshal(lines.Bytes(), &got) != nil {
			break
		}
		l.mu.Lock()
		reply := l.waiting[got.ID]
		delete(l.waiting, got.ID)
		l.mu.Unlock()
		if reply != nil {
			reply <- got
		}
	}
	conn.Close()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, reply := range l.waiting {
		close(reply)
	}
	l.conn, l.waiting = nil, nil
}
