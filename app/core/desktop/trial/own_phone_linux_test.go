//go:build trial && phone

package trial

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ownFile adds a WireGuard file from the memory of the phone and opens what is inside.
func ownFile(t *testing.T, server *vpnServer) {
	place := openCluster(t)
	path := filepath.Join(t.TempDir(), "cluster.conf")
	must(t, os.WriteFile(path, []byte(place.file(computer)), 0o600))
	adb(t, "push", path, "/sdcard/Download/cluster.conf")
	output("adb", "shell", "am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d file:///sdcard/Download/cluster.conf")
	server.forget()

	openPage(t, "Settings", "Your own connections")
	tap(t, "Your own connections")
	tap(t, "Add")
	photo(t, "5-own-add")
	tap(t, "Choose a file")
	time.Sleep(3 * time.Second)
	photo(t, "5-own-files")
	if found, _ := find(5*time.Second, "cluster.conf"); found == nil {
		tap(t, "Show roots")
		tap(t, "Downloads", "Download")
		photo(t, "5-own-downloads")
	}
	file := look(t, "cluster.conf")
	touch(t, file)
	if found, _ := find(8*time.Second, "A new connection"); found == nil { // the picker of Android 11 has files that a touch does not open
		t.Log("the file has not opened: ", output("adb", "logcat", "-d", "-t", "60", "*:W"))
		at := number.FindAllString(file.Bounds, 4)
		adb(t, "shell", "input", "swipe", at[0], at[1], at[0], at[1], "1200")
		photo(t, "5-own-chosen")
		tap(t, "Select", "Open")
	}
	look(t, "A new connection")
	photo(t, "5-own-new")
	tap(t, "Add")
	look(t, "Check the server\nIt answers")
	photo(t, "5-own-file")
	for _, site := range []string{insideSite, "node1.cluster.example", "node1.trial.local"} {
		if code, address := visit("http://" + site + "/"); code != "200" || address != insideSite {
			t.Error("does not open:", site, code, address)
		}
	}
	before := server.count("example.com")
	if code, address := visit("https://example.com"); code != "200" || !strings.HasPrefix(address, "198.18.") || server.count("example.com") == before {
		t.Error("the rest must go as usual:", code, address)
	}
	back := func() { adb(t, "shell", "input", "keyevent", "BACK"); time.Sleep(time.Second) }
	back()
	back()
	back()
	look(t, "cluster: through your own file")
	photo(t, "5-own-home")

	place.stop()
	for _, site := range []string{insideSite, "node1.cluster.example"} {
		if code, _ := visit("http://" + site + "/"); code != "000" {
			t.Error("open without its server:", site, code)
		}
	}
	look(t, "cluster: the server does not answer")
	photo(t, "5-own-silent")
	if heard := server.heardOf(); len(heard) > 0 {
		t.Error("the server of the hub has heard of the cluster:", heard)
	}
	if strange := place.strange(); len(strange) > 0 {
		t.Error("the DNS server of the file has heard of:", strange)
	}
	tap(t, "cluster: the server does not answer")
	openPage(t, "cluster\n", "Check the server")
	tap(t, "Remove")
	look(t, "Remove cluster?")
	tap(t, "Remove")
	look(t, "A WireGuard file for a network at work")
	back()
	look(t, "VPN is on")
}
