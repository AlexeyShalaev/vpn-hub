//go:build trial && phone

package trial

import (
	"strings"
	"testing"
	"time"
)

// TestSignInWithTheBrowser goes from the app to a page in the browser of the phone and back. It runs after
// TestPhone and starts with an empty app.
func TestSignInWithTheBrowser(t *testing.T) {
	const browser = "com.android.chrome"
	if !strings.Contains(adb(t, "shell", "pm list packages "+browser), browser) {
		t.Skip("this phone has no browser")
	}
	// without the questions of a browser that is opened for the first time
	adb(t, "shell", "echo 'chrome --disable-fre --no-first-run --no-default-browser-check' > /data/local/tmp/chrome-command-line")
	adb(t, "shell", "am set-debug-app --persistent "+browser)

	// the emulator of Android 8 has a second browser, and the phone would ask which one to open
	adb(t, "shell", "pm disable-user org.chromium.webview_shell || true")

	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	defer server.close()
	hub := openHub(t, computer, address[strings.LastIndex(address, ":")+1:])

	adb(t, "shell", "pm clear "+appID)
	adb(t, "shell", "am", "start", "-n", appID+"/.MainActivity")
	tap(t, "Enter the address")
	home := strings.Replace(hub.URL, "127.0.0.1", computer, 1)
	write(t, home)
	tap(t, "Continue")
	look(t, "Sign in with the browser")
	photo(t, "8-sign-in")
	tap(t, "Sign in with the browser")
	look(t, "Allow this phone")
	photo(t, "8-browser")
	defer func() {
		if t.Failed() {
			t.Log(output("adb", "logcat", "-d", "-t", "400", "-s", "ActivityTaskManager:*", "chromium:*", "cr_*", "cr_UrlHandler:*", "flutter:*"))
		}
	}()
	for try := range 6 { // a browser drops a touch that comes before it has drawn the page
		button, _ := find(5*time.Second, "Allow this phone")
		if button == nil { // on the way back
		} else if try%2 == 0 {
			touch(t, *button)
		} else { // the browser of Android 8 has dropped three touches in a row
			adb(t, "shell", "input keyevent TAB && input keyevent ENTER")
		}
		if found, _ := find(15*time.Second, "The servers are ready", "Going back", "VPN is off"); found != nil {
			break
		}
	}
	look(t, "The servers are ready") // the hub has checked that this app knows the secret, see hub_test.go
	photo(t, "8-connected")
	tap(t, "Continue")
	look(t, "VPN is off")
	t.Run("a television", func(t *testing.T) { connectsTelevision(t, home) })
}
