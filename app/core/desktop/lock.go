package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"path/filepath"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
	"github.com/AlexeyShalaev/vpn-hub/app/core/sealed"
)

// "No internet without the VPN". The internet past the VPN is closed from the moment the person turns the VPN on until
// they turn it off, whatever happens to the VPN, to this service and to the computer in between. How: see core/lock.go.

var closeInternet, openInternet, lockError = core.CloseInternet, core.OpenInternet, core.LockError

// closedFile is there while the internet is closed, so that the next start of the service closes it again. It holds the
// servers of other VPNs, see core.CloseInternet.
const closedFile = "closed"

func locks(st hub.State) bool {
	_, place := st.Place()
	return st.Lock && (place || len(st.Hubs) > 0)
}

// lockAtStart continues what the service before did, or removes what it has left.
func (v *VPN) lockAtStart() {
	if v.pausedNow() == nil && closedBefore(&v.store) {
		v.setWanted(true)
		v.closeNet()
		return
	}
	if err := openInternet(); err != nil {
		log.Printf("the internet past the VPN was not opened: %v", err)
	} else if v.pausedNow() != nil {
		_ = v.store.Delete(closedFile) // see closeForEnd
	}
}

// closedBefore is also true after a pause that has ended while there was no service. It is false when the files cannot be
// read: a person without their hubs needs the internet to get them back.
func closedBefore(store *hub.Store) bool {
	st, err := store.State()
	mark, e := store.Read(closedFile)
	if p := savedPause(store); p != nil && p.left() <= 0 {
		mark = "over"
	}
	return err == nil && e == nil && mark != "" && locks(st)
}

func serversIn(store *hub.Store) (servers []netip.Addr) {
	text, _ := store.Read(closedFile)
	for one := range strings.FieldsSeq(text) {
		if ip, err := netip.ParseAddr(one); err == nil {
			servers = append(servers, ip)
		}
	}
	return servers
}

// fitLock is for every change of the settings and of the switch.
func (v *VPN) fitLock() {
	st, err := v.store.State()
	if err != nil {
		log.Printf("cannot read whether to close the internet: %v", err)
		return
	}
	if state, _ := v.now(); !locks(st) {
		v.openNet()
	} else if state != off && v.isWanted() {
		v.closeNet()
	}
}

func (v *VPN) closeNet() {
	v.locking.Lock()
	defer v.locking.Unlock()
	if v.closed.Load() {
		return
	}
	v.closed.Store(true)
	_ = closeInternet(serversIn(&v.store), func(servers []netip.Addr) { // the error is in the log and in the status
		if err := v.store.Write(closedFile, strings.Trim(fmt.Sprint(servers), "[]")+"\n"); err != nil {
			log.Printf("cannot remember that the internet is closed: %v", err)
		}
	})
	log.Print("the internet past the VPN is closed")
}

// openNet is repeated by keepFresh after an error.
func (v *VPN) openNet() {
	v.locking.Lock()
	defer v.locking.Unlock()
	if !v.closed.Load() {
		return
	}
	if err := openInternet(); err != nil {
		log.Printf("the internet past the VPN is not opened: %v", err)
		return
	}
	v.closed.Store(false)
	if err := v.store.Delete(closedFile); err != nil {
		log.Printf("cannot remember that the internet is open: %v", err)
	}
	log.Print("the internet past the VPN is open")
}

// OpenInternet is the way out when the window cannot reach the service: "vpnhub-service open" turns the VPN off and
// opens the internet, also without the service.
func OpenInternet(dir string) error {
	silent := errors.New("the service does not answer, remove the app or restart the computer")
	done := make(chan error, 1)
	go func() {
		var service client.Link
		if _, err := service.Ask("stop", json.RawMessage(`"`+openAnyway+`"`)); err != nil {
			done <- nil // there is no service
			return
		}
		for range 50 {
			if now, err := service.Ask("status", nil); err != nil || !isClosed(now) {
				done <- nil
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		done <- silent
	}()
	err := silent
	select {
	case err = <-done:
	case <-time.After(15 * time.Second):
	}
	store := storeIn(dir)
	return errors.Join(err, openInternet(), store.Delete("on"), store.Delete(pauseFile), store.Delete(closedFile))
}

// LockAtStart closes the internet when the computer starts, before there is a network and before the service.
func LockAtStart(dir string) error {
	if store := storeIn(dir); closedBefore(&store) {
		return closeInternet(serversIn(&store), func([]netip.Addr) {})
	}
	return nil
}

func isClosed(status json.RawMessage) bool {
	var text string
	var now struct{ Lock string }
	return json.Unmarshal(status, &text) == nil && json.Unmarshal([]byte(text), &now) == nil && now.Lock != ""
}

func storeIn(dir string) hub.Store {
	return hub.Store{Dir: filepath.Join(dir, "store"), Seal: sealed.Close, Unseal: sealed.Open}
}
