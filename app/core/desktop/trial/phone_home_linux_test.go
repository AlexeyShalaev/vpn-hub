//go:build trial && phone

package trial

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

const pauseOfTheTrial = 45 * time.Second // see PAUSE in app-android.yml

// homeScreen tries what the app puts into Android itself: widgets, the long press on the icon, the notification.
// The app speaks Russian here and the phone English, so the widgets must follow the app.
func homeScreen(t *testing.T, android int, hub *fakeHub, amsterdam *vpnServer, openApp func(*testing.T)) {
	helsinki := &vpnServer{}
	address, err := helsinki.open("127.0.0.1:0")
	must(t, err)
	defer helsinki.close()
	_, port, _ := net.SplitHostPort(address)
	more := ""
	for i, name := range []string{"Хельсинки", "Франкфурт", "Осло", "Лондон", "Рим", "Париж", "Вена", "Прага"} {
		more += fmt.Sprintf(`, {"id": "s%d", "name": %q, "location": "", "state": "ready", "connections": [{"proto": "outline", "state": "ready",
			"core": {"type": "ss", "server": %q, "port": %s, "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`,
			i+2, name, computer, port, password)
		port = "9" // nobody is there
	}
	hub.more.Store(more)

	shell := func(command string) string { return output("adb", "shell", command) }
	press := func(key string) {
		shell("input keyevent " + key)
		time.Sleep(time.Second)
	}
	// scroll finds what is further down, or on the next page of the home screen
	scroll := func(t *testing.T, move string, texts ...string) node {
		t.Helper()
		for range 6 {
			if found, _ := find(4*time.Second, texts...); found != nil {
				return *found
			}
			shell("input swipe " + move)
			time.Sleep(time.Second)
		}
		return look(t, texts...)
	}
	const down, left = "540 1700 540 900 400", "900 1500 150 1500 250"
	home := func(t *testing.T, texts ...string) node {
		t.Helper()
		press("HOME")
		press("HOME") // the first one may lead to the page that was seen last, and the others are to the left of it
		return scroll(t, left, texts...)
	}
	pages := func(t *testing.T, name string) {
		t.Helper()
		home(t, "Сменить город", "Ещё") // drawn
		press("HOME")
		for i := range 3 {
			photo(t, fmt.Sprintf("home-%s-%d", name, i+1))
			shell("input swipe " + left)
			time.Sleep(1500 * time.Millisecond)
		}
	}
	through := func(t *testing.T, server *vpnServer) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			before := server.count("example.com")
			code, ip := visit("https://example.com")
			if code == "200" && strings.HasPrefix(ip, "198.18.") && server.count("example.com") > before {
				return
			}
			if time.Since(started) > 45*time.Second {
				photo(t, "home-not-through")
				t.Fatalf("not through this server: %s %s", code, ip)
			}
		}
	}
	past := func(t *testing.T) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			code, ip := visit("https://example.com")
			if code == "200" && !strings.HasPrefix(ip, "198.18.") {
				return
			}
			if time.Since(started) > 20*time.Second {
				photo(t, "home-not-off")
				t.Fatalf("the VPN is still on: %s %s", code, ip)
			}
		}
	}
	language := func(t *testing.T, settings, part, row, name string) {
		t.Helper()
		openApp(t)
		for range 3 {
			if first, _ := find(15*time.Second, settings); first != nil {
				break
			}
			press("BACK") // it is where it was left, not still starting
		}
		tap(t, settings)
		tap(t, part)
		touch(t, scroll(t, down, row))
		tap(t, name)
	}
	open := func(t *testing.T, screen string) {
		t.Helper()
		adb(t, "shell", "am", "start", "-n", appID+"/.MainActivity", "-a", appID+"."+screen)
	}
	// notifications opens them and gives a button of ours. The widgets behind them are described with the same words, but
	// have others written on them.
	notifications := func(t *testing.T, button string) node {
		t.Helper()
		adb(t, "shell", "cmd", "statusbar", "expand-notifications")
		written := func() *node {
			for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
				for _, n := range screen() {
					if strings.EqualFold(n.Text, button) {
						return &n
					}
				}
			}
			return nil
		}
		if found := written(); found != nil {
			return *found
		}
		at := number.FindAllString(look(t, "Нет ответа").Bounds, 4) // it is folded
		shell(fmt.Sprintf("input swipe 540 %s 540 1900 600", at[1]))
		found := written()
		if found == nil {
			photo(t, "missing-button")
			t.Fatalf("no button %q in the notification", button)
		}
		return *found
	}
	shade := func(t *testing.T, name string) {
		t.Helper()
		adb(t, "shell", "cmd", "statusbar", "expand-notifications")
		time.Sleep(3 * time.Second)
		photo(t, name)
		shell("cmd statusbar collapse")
	}
	newLauncher := func() {
		launcher, _, _ := strings.Cut(shell("cmd package resolve-activity --brief -c android.intent.category.HOME -a android.intent.action.MAIN | tail -1"), "/")
		shell("am force-stop " + launcher)
		time.Sleep(8 * time.Second)
	}
	longPress := func(t *testing.T, line ...string) {
		t.Helper()
		if android >= 31 {
			press("HOME")
			press("ALL_APPS")
		} else { // the launcher of Android 11 gets stuck at times and keeps its button "Apps list"
			for try := range 6 {
				press("HOME")
				shell("input swipe 540 " + []string{"1900 540 500 300", "1400 540 200 200"}[try%2])
				button, _ := find(3*time.Second, "Apps list")
				if button == nil {
					break
				}
				if android == 30 && try == 5 {
					t.Skip("the launcher of this Android does not open its list of apps; the other ones show our quick actions")
				}
				t.Log("the list of apps has not opened")
				if try%2 == 1 {
					newLauncher()
				}
			}
		}
		scroll(t, down, "VPN Hub")
		time.Sleep(2 * time.Second) // it may still move
		icon := look(t, "VPN Hub")
		at := number.FindAllString(icon.Bounds, 4)
		x, _ := strconv.Atoi(at[0])
		y, _ := strconv.Atoi(at[1])
		shell(fmt.Sprintf("input swipe %d %d %d %d 1500", x+70, y+70, x+70, y+70))
		time.Sleep(time.Second)
		if found, _ := find(5*time.Second, "Change city", "Shortcuts"); found != nil && found.Text == "Shortcuts" {
			touch(t, *found) // Android 17 folds them
		} else if found == nil {
			shell(fmt.Sprintf("input swipe %d %d %d %d 2500", x+70, y+70, x+70, y+70))
		}
		look(t, "Change city")
		photo(t, "home-icon")
		tap(t, line...)
	}

	inTheApp := func(t *testing.T, city string) { // its first screen names the same city
		t.Helper()
		open(t, "CITIES")
		look(t, "Город")
		press("BACK")
		look(t, "Сменить город\n"+city)
	}
	// ready brings the VPN to a known state, so that one failure does not become many
	ready := func(t *testing.T) {
		t.Helper()
		shell("cmd statusbar collapse")
		home(t, "Включить VPN", "Выключить VPN")
		if chosen, _ := find(2*time.Second, "Амстердам, выбран"); chosen == nil {
			tap(t, "Амстердам")
		}
		if off, _ := find(2*time.Second, "Включить VPN"); off != nil {
			touch(t, *off)
		}
		look(t, "VPN включён")
	}

	open(t, "CITIES")
	look(t, "Хельсинки") // the hub has sent the new servers
	press("BACK")
	language(t, "Settings", "The app", "Language", "Русский")
	for _, kind := range []string{"Большой", "Маленький", "Широкий"} {
		touch(t, scroll(t, down, "Виджет на экран телефона"))
		tap(t, kind)
		look(t, "Add automatically", "Add to home screen", "Add")
		photo(t, "home-add-"+map[string]string{"Большой": "large", "Маленький": "small", "Широкий": "wide"}[kind])
		tap(t, "Add automatically", "Add to home screen", "Add")
	}
	if android >= 37 { // its launcher sometimes draws a new widget twice, and one of the two never changes again
		home(t, "Сменить город", "Ещё")
		time.Sleep(10 * time.Second) // it saves them a little later, and one stopped too early forgets all three
		newLauncher()
	}
	pages(t, "on")

	t.Run("the button switches", func(t *testing.T) {
		touch(t, home(t, "Выключить VPN"))
		look(t, "VPN выключен")
		past(t)
		pages(t, "off")
		touch(t, home(t, "Включить VPN"))
		look(t, "VPN включён")
		through(t, amsterdam)
	})

	t.Run("a tap on a city", func(t *testing.T) {
		touch(t, home(t, "Хельсинки")) // the app is open behind and does it
		look(t, "Хельсинки, выбран")
		through(t, helsinki)
		pages(t, "city")
		inTheApp(t, "Хельсинки")
		adb(t, "install", "-r", os.Getenv("APK")) // the app is not open now, and the widget must be there again
		through(t, helsinki)
		touch(t, home(t, "Амстердам"))
		look(t, "Амстердам, выбран")
		through(t, amsterdam)
		inTheApp(t, "Амстердам")
		photo(t, "home-app")
		shell("logcat -c") // Android 8 may refuse
		touch(t, home(t, "Ещё", "Сменить город"))
		if found, _ := find(8*time.Second, "Город"); found == nil { // the launcher drops a touch while it draws the widget anew
			t.Log("the list of cities has not opened, once more:\n", shell("logcat -d -s ActivityTaskManager:* ActivityManager:* AppWidgetServiceImpl:* InputDispatcher:*"))
			photo(t, "home-more-lost")
			touch(t, home(t, "Ещё", "Сменить город"))
		}
		look(t, "Город")
		photo(t, "home-more")
	})

	t.Run("the notification", func(t *testing.T) {
		ready(t)
		press("HOME")
		told(t, "VPN включён", "(Амстердам)", "Сменить город", "Выключить", "android.showChronometer=Boolean (true)")
		shade(t, "home-notification")
		// the time stands still when the server does not answer, and the buttons can be found
		touch(t, home(t, "Осло"))
		look(t, "Нет ответа")
		pages(t, "trouble")
		change := notifications(t, "Сменить город")
		photo(t, "home-notification-trouble")
		touch(t, change)
		look(t, "Город")
		press("HOME")
		touch(t, notifications(t, "Выключить"))
		shell("cmd statusbar collapse")
		past(t)
		home(t, "VPN выключен")
		touch(t, home(t, "Амстердам"))
		look(t, "Амстердам, выбран")
		look(t, "VPN выключен") // choosing does not switch
	})

	// lengths opens the choice of a pause in the app
	lengths := func(t *testing.T) {
		t.Helper()
		openApp(t)
		if button, _ := find(10*time.Second, "Пауза"); button == nil {
			press("BACK") // another screen was open
		}
		tap(t, "Пауза")
	}
	// pausing turns the VPN off for a while in the app. It gives the end of the pause.
	pausing := func(t *testing.T, name string) time.Time {
		t.Helper()
		ready(t)
		lengths(t)
		look(t, "1 час")
		if name != "" {
			photo(t, name+"-choose")
		}
		tap(t, "15 минут")
		end := time.Now().Add(pauseOfTheTrial)
		look(t, "Пауза до")
		if name != "" {
			photo(t, name)
		}
		press("HOME")
		past(t)
		return end
	}
	// back waits for the VPN, which nobody turns on
	back := func(t *testing.T, end time.Time) {
		t.Helper()
		time.Sleep(time.Until(end) - 4*time.Second)
		if _, ip := visit("https://example.com"); strings.HasPrefix(ip, "198.18.") && time.Until(end) > 0 {
			t.Error("the pause has ended too early")
		}
		through(t, amsterdam)
		t.Logf("a site opens through the VPN %.1f s after the end", time.Since(end).Seconds())
	}

	t.Run("a pause from the notification", func(t *testing.T) {
		ready(t)
		lengths(t)
		tap(t, "Своё время…")
		tap(t, "Часы: больше")
		tap(t, "Поставить на паузу")
		look(t, "Пауза до")
		tap(t, "Включить сейчас")
		look(t, "VPN включён")
		press("HOME")
		through(t, amsterdam)
		touch(t, home(t, "Осло"))
		look(t, "Нет ответа")
		button := notifications(t, "Пауза 1:30 ч") // the length that the person has set last
		photo(t, "pause-notification")
		touch(t, button)
		end := time.Now().Add(pauseOfTheTrial)
		told(t, "VPN на паузе до", "Включить сейчас", "Не включать")
		photo(t, "paused-notification")
		shell("cmd statusbar collapse")
		past(t)
		touch(t, home(t, "Амстердам"))
		look(t, "Пауза до") // choosing does not switch
		photo(t, "paused-home")
		back(t, end)
		home(t, "VPN включён")
	})

	t.Run("a pause while the phone sleeps", func(t *testing.T) {
		end := pausing(t, "paused-app")
		t.Log(shell("dumpsys alarm | grep -A 4 " + appID + " | head -30"))
		shell("dumpsys battery unplug")
		press("SLEEP")
		t.Log(shell("dumpsys deviceidle force-idle"))
		time.Sleep(time.Until(end))
		told(t, "VPN включён") // the emulated processor does not sleep, a real one may until the person takes the phone
		t.Logf("on %.1f s after the end", time.Since(end).Seconds())
		shell("dumpsys deviceidle unforce")
		shell("dumpsys battery reset")
		press("WAKEUP")
		shell("wm dismiss-keyguard")
		through(t, amsterdam)
	})

	t.Run("the person ends the pause", func(t *testing.T) {
		pausing(t, "")
		openApp(t)
		tap(t, "Включить сейчас")
		look(t, "VPN включён")
		press("HOME")
		through(t, amsterdam)
		end := pausing(t, "")
		openApp(t)
		tap(t, "Не включать")
		look(t, "VPN выключен")
		press("HOME")
		time.Sleep(time.Until(end) + 5*time.Second)
		past(t)
	})

	t.Run("Android closes the app in a pause", func(t *testing.T) {
		end := pausing(t, "")
		t.Log(shell("su 0 kill -9 $(pidof " + appID + "); sleep 3; pidof " + appID + "; dumpsys activity services " + appID + " | grep -E 'ServiceRecord|isForeground|restart'"))
		past(t)
		back(t, end)
	})

	restart := func(t *testing.T) {
		t.Helper()
		time.Sleep(5 * time.Second) // Android writes changed settings to the disk a moment later, and this restart does not wait
		adb(t, "reboot")
		time.Sleep(10 * time.Second)
		for over := time.Now().Add(6 * time.Minute); !strings.HasPrefix(output("timeout", "20", "adb", "shell", "getprop", "sys.boot_completed"), "1"); time.Sleep(2 * time.Second) {
			if time.Now().After(over) { // adb loses the phone now and then while it starts
				t.Fatal("the phone does not start")
			}
		}
		time.Sleep(15 * time.Second)
		shell("wm dismiss-keyguard")
	}

	t.Run("a restart of the phone in a pause", func(t *testing.T) {
		end := pausing(t, "")
		restart(t)
		time.Sleep(time.Until(end))
		through(t, amsterdam)
		home(t, "VPN включён")
	})

	t.Run("no pause when the phone allows no internet without the VPN", func(t *testing.T) {
		if android < 29 {
			t.Skip("Android 8 does not tell the app about it")
		}
		ready(t)
		shell("settings put secure always_on_vpn_app " + appID)
		shell("settings put secure always_on_vpn_lockdown 1")
		restart(t)
		through(t, amsterdam) // Android has turned it on
		told(t, "VPN включён")
		if strings.Contains(messages(), "Пауза 1") {
			t.Error("the notification offers a pause")
		}
		// nor for the seconds when it connects: every one since the start of the phone had two buttons
		all := output("adb", "shell", "logcat -d -b events | grep notification_enqueue | grep "+appID+",1,")
		if !strings.Contains(all, "actions=2") || strings.Contains(all, "actions=3") {
			t.Error("a notification has offered a pause:\n", all)
		}
		openApp(t)
		look(t, "Выключить")
		photo(t, "pause-lockdown")
		if button, _ := find(3*time.Second, "Пауза"); button != nil {
			t.Error("the app offers a pause")
		}
		shell("settings delete secure always_on_vpn_app")
		shell("settings delete secure always_on_vpn_lockdown")
		restart(t)
	})

	t.Run("switched by the tile", func(t *testing.T) {
		ready(t)
		touch(t, home(t, "Выключить VPN"))
		past(t)
		tile := appID + "/." + "HubTile"
		shell("cmd statusbar add-tile " + tile)
		time.Sleep(3 * time.Second)
		if android >= 30 {
			shell("cmd statusbar click-tile " + tile)
		} else { // the command does nothing here
			shell("cmd statusbar expand-settings")
			time.Sleep(2 * time.Second)
			photo(t, "home-tile")
			tap(t, "VPN Hub")
		}
		home(t, "VPN включён")
		through(t, amsterdam)
	})

	t.Run("a long press on the icon", func(t *testing.T) {
		ready(t)
		longPress(t, "Change city")
		look(t, "Город")
		longPress(t, "What goes direct")
		look(t, "Что куда идёт")
		through(t, amsterdam)
		longPress(t, "VPN on or off", "Turn the VPN on or off")
		past(t)
		home(t, "VPN выключен")
		longPress(t, "VPN on or off", "Turn the VPN on or off")
		through(t, amsterdam)
	})

	t.Run("another app cannot switch", func(t *testing.T) {
		ready(t)
		for _, command := range []string{
			"am start -n " + appID + "/.SwitchActivity",
			"am broadcast -n " + appID + "/.HubWidget -a " + appID + ".OFF",
			"am startservice -n " + appID + "/.HubVpnService -a " + appID + ".STOP",
		} {
			t.Log(command, shell(command+" 2>&1"))
		}
		time.Sleep(3 * time.Second)
		through(t, amsterdam)
	})

	t.Run("without the permission the button opens the app", func(t *testing.T) {
		ready(t)
		touch(t, home(t, "Выключить VPN"))
		past(t)
		shell("appops set " + appID + " ACTIVATE_VPN default")
		touch(t, home(t, "Включить VPN"))
		look(t, "Настройки", "Напрямую", "Город") // only the app has these
		shell("appops set " + appID + " ACTIVATE_VPN allow")
		press("HOME")
		openApp(t) // it looks again
		look(t, "Настройки", "Напрямую", "Город")
		touch(t, home(t, "Включить VPN"))
		through(t, amsterdam)
	})

	t.Run("dark and large", func(t *testing.T) {
		ready(t)
		if android >= 30 {
			shell("cmd uimode night yes")
			pages(t, "dark")
			shade(t, "home-notification-dark")
			shell("cmd uimode night no")
		}
		for name, scale := range map[string]string{"large": "1.3", "largest": "2.0"} {
			shell("settings put system font_scale " + scale)
			time.Sleep(3 * time.Second)
			pages(t, name)
		}
		shell("settings put system font_scale 1.0")
		time.Sleep(3 * time.Second)
	})

	t.Run("a restart of the phone", func(t *testing.T) {
		ready(t)
		restart(t)
		home(t, "VPN выключен")
		photo(t, "home-restarted")
		touch(t, home(t, "Включить VPN"))
		through(t, amsterdam)
	})

	ready(t)
	touch(t, home(t, "Авто"))
	look(t, "Авто, выбран")
	hub.more.Store("")
	language(t, "Настройки", "Приложение", "Язык", "Как в системе")
	press("BACK")
	press("BACK")
	look(t, "VPN is on")
	home(t, "The VPN is on")
	through(t, amsterdam)
}
