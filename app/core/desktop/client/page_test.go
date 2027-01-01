package client

import "testing"

func TestWhatOpensInABrowser(t *testing.T) {
	for page, opens := range map[string]bool{
		"https://hub.example.com/pair?x=1#y":                      true,
		"http://127.0.0.1:23119/api/v1/auth/entry?to=%2F&sign=ab": true, // the hub on this computer
		"http://[::1]:23119/":                                     true,
		"http://hub.example.com/":                                 false, "http://192.168.1.5/": false, "http://127.0.0.1.example.com/": false,
		"http://127.0.0.1@example.com/": false, "file:///C:/Windows/System32/calc.exe": false, "file://127.0.0.1/c$/x": false,
		"calc.exe": false, `C:\Windows\System32\calc.exe`: false, "ms-settings://127.0.0.1": false, "": false,
	} {
		if got, err := WebPage(page); (err == nil) != opens || opens && got != page {
			t.Errorf("%q: %q, %v", page, got, err)
		}
	}
}
