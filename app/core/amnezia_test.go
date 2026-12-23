package core

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/metacubex/amneziawg-go/device"
	"github.com/metacubex/wireguard-go/conn"
	wg "github.com/metacubex/wireguard-go/device"
	"github.com/metacubex/wireguard-go/tun"
)

// pipe is a network card made of two channels.
type pipe struct {
	out, in chan []byte
	waiting chan struct{} // Read was called
	events  chan tun.Event
}

func newPipe() *pipe {
	return &pipe{make(chan []byte), make(chan []byte, 8), make(chan struct{}, 8), make(chan tun.Event)}
}

func (p *pipe) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case p.waiting <- struct{}{}:
	default:
	}
	packet, ok := <-p.out
	if !ok {
		return 0, os.ErrClosed
	}
	sizes[0] = copy(bufs[0][offset:], packet)
	return 1, nil
}

func (p *pipe) Write(bufs [][]byte, offset int) (int, error) {
	for _, b := range bufs {
		p.in <- bytes.Clone(b[offset:])
	}
	return len(bufs), nil
}

func (p *pipe) File() *os.File           { return nil }
func (p *pipe) MTU() (int, error)        { return 1280, nil }
func (p *pipe) Name() (string, error)    { return "pipe", nil }
func (p *pipe) Events() <-chan tun.Event { return p.events }
func (p *pipe) BatchSize() int           { return 1 }
func (p *pipe) Close() error             { return nil }

// The core starts a connection, and only then gives it the settings. The first packet must be good all the same: it is
// a question to DNS, and the answer to its repetition comes in five seconds. See third_party/amneziawg-go/README.md.
func TestFirstPacketOfAmnezia(t *testing.T) {
	const sizes = "jc=3\njmin=10\njmax=50\ns1=30\ns2=40\ns3=50\ns4=21\nh1=100\nh2=200\nh3=300\nh4=400\n"
	keys := func() (private, public string) {
		key, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(key.Bytes()), hex.EncodeToString(key.PublicKey().Bytes())
	}
	set := func(d *device.Device, settings string) {
		if err := d.IpcSet(settings); err != nil {
			t.Fatal(err)
		}
	}
	free, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.LocalAddr().(*net.UDPAddr).Port
	free.Close()

	serverKey, serverPublic := keys()
	clientKey, clientPublic := keys()
	quiet := wg.NewLogger(wg.LogLevelSilent, "")

	inside := newPipe()
	server := device.NewDevice(inside, conn.NewDefaultBind(), quiet, 1)
	defer func() { close(inside.out); server.Close() }()
	set(server, fmt.Sprintf("private_key=%s\nlisten_port=%d\n%spublic_key=%s\nallowed_ip=10.0.0.2/32\n",
		serverKey, port, sizes, clientPublic))
	if err := server.Up(); err != nil {
		t.Fatal(err)
	}

	card := newPipe()
	client := device.NewDevice(card, conn.NewDefaultBind(), quiet, 1)
	defer func() { close(card.out); client.Close() }()
	<-card.waiting // for a packet, and the settings are not there yet
	set(client, fmt.Sprintf("private_key=%s\n%spublic_key=%s\nendpoint=127.0.0.1:%d\nallowed_ip=0.0.0.0/0\n",
		clientKey, sizes, serverPublic, port))

	packet := make([]byte, 60)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	copy(packet[12:], net.IPv4(10, 0, 0, 2).To4())
	copy(packet[16:], net.IPv4(10, 0, 0, 1).To4())
	copy(packet[20:], "the first question")
	card.out <- packet
	time.Sleep(20 * time.Millisecond) // the core does not wait for the device either
	if err := client.Up(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-inside.in:
		if !bytes.Equal(got, packet) {
			t.Fatalf("the server got %x", got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the first packet is lost")
	}
}
