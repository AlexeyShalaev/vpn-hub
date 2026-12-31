//go:build trial && phone

package trial

import (
	"net"
	"strings"
	"testing"
	"time"
)

// TestPhoneWithoutAHub is a person with nothing but a key. It runs after TestPhone and starts with an empty app.
func TestPhoneWithoutAHub(t *testing.T) {
	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	defer server.close()
	_, port, _ := net.SplitHostPort(address)

	adb(t, "shell", "pm clear "+appID)
	adb(t, "shell", "am", "start", "-n", appID+"/.MainActivity")
	tap(t, "Add a key or a subscription")
	tap(t, "Paste the text")
	time.Sleep(2 * time.Second)
	write(t, ownKey(computer+":"+port))
	tap(t, "Next")
	look(t, "A new connection")
	photo(t, "9-own-key")
	tap(t, "Add")
	look(t, "Check the server\nIt answers")
	photo(t, "9-own-answers")
	tap(t, "Continue")
	look(t, "VPN is off")
	tap(t, "Turn the VPN on")
	for _, answer := range []string{"OK", "Allow"} { // Android asks again after the app was emptied, but not each one
		if question, _ := find(8*time.Second, answer); question != nil {
			touch(t, *question)
		}
	}
	look(t, "VPN is on")
	photo(t, "9-own-on")
	before := server.count("example.com")
	if code, ip := visit("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("example.com") == before {
		t.Error("past the VPN:", code, ip)
	}
	openPage(t, "Settings", "Your own connections")
	photo(t, "9-own-settings")
	adb(t, "shell", "pm clear "+appID) // the VPN goes off with it
}
