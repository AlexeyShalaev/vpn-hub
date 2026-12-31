package desktop

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

func TestOnlySignedAndNewerVersionsAreInstalled(t *testing.T) {
	if UpdateFiles[System()] == "" {
		t.Skip("there is no package for it")
	}
	public, private, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	installer, served := []byte("the new version"), []byte(nil)
	build := func(signer ed25519.PrivateKey, system, version string) release.Build {
		hash := sha256.Sum256(installer)
		b := release.Build{Version: version, Size: int64(len(installer)), SHA256: hex.EncodeToString(hash[:])}
		b.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(signer, b.Signed(system)))
		return b
	}
	var offered release.Build
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app.json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"windows": "9.9.9", "builds": map[string]release.Build{System(): offered}})
			return
		}
		_, _ = w.Write(served)
	}))
	defer server.Close()
	defer func(key, from string) { release.Key, release.From = key, from }(release.Key, release.From)
	release.Key, release.From = base64.StdEncoding.EncodeToString(public), server.URL
	v := opened(t, server.URL)
	v.Version = "0.6.0"

	changed := build(private, System(), "0.6.1")
	changed.Version = "0.7.0"
	other := "windows"
	if System() == other {
		other = "linux"
	}
	for name, one := range map[string]struct {
		build  release.Build
		served string
		good   bool
	}{
		"good":                      {build(private, System(), "0.6.1"), "the new version", true},
		"a signature of a stranger": {build(stranger, System(), "0.6.1"), "the new version", false},
		"for another system":        {build(private, other, "0.6.1"), "the new version", false},
		"another version":           {changed, "the new version", false},
		"older":                     {build(private, System(), "0.5.9"), "the new version", false},
		"the same":                  {build(private, System(), "0.6.0"), "the new version", false},
		"no signature":              {release.Build{Version: "0.6.1", Size: 15}, "the new version", false},
		"another file":              {build(private, System(), "0.6.1"), "the bad version", false},
		"a longer file":             {build(private, System(), "0.6.1"), "the new version and more", false},
		"a shorter file":            {build(private, System(), "0.6.1"), "the new", false},
	} {
		offered, served = one.build, []byte(one.served)
		err := v.update()
		if (err == nil) != one.good || (v.ready != "") != one.good {
			t.Errorf("%s: %v, ready %q", name, err, v.ready)
		}
		left, e := os.ReadFile(filepath.Join(v.updateDir(), UpdateFiles[System()]))
		if one.good && string(left) != "the new version" {
			t.Errorf("%s: %q %v", name, left, e)
		}
		if !one.good && v.install() == nil {
			t.Errorf("%s: it is installed", name)
		}
		if v.loaded.Load() != -1 {
			t.Error("still loading")
		}
		v.ready = ""
	}
	offered = build(private, System(), "0.5.9")
	if version, err := v.Handle("offer", nil); err != nil || version != "" {
		t.Error("an old version is no news:", version, err)
	}
	offered = build(private, System(), "0.10.0")
	if version, err := v.Handle("offer", nil); err != nil || version != "0.10.0" {
		t.Error(version, err)
	}
	server.Close()
	if _, err := v.Handle("offer", nil); err == nil || errors.Is(err, release.ErrOld) {
		t.Error("nobody answers:", err)
	}
}

func TestNewVersionsWaitForAQuietMoment(t *testing.T) {
	if UpdateFiles[System()] == "" {
		t.Skip("there is no package for it")
	}
	public, private, _ := ed25519.GenerateKey(nil)
	installer := []byte("the new version")
	hash := sha256.Sum256(installer)
	offered := release.Build{Version: "1.3.0", Size: int64(len(installer)), SHA256: hex.EncodeToString(hash[:])}
	offered.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(private, offered.Signed(System())))
	loads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app.json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"builds": map[string]release.Build{System(): offered}})
			return
		}
		loads++
		_, _ = w.Write(installer)
	}))
	defer server.Close()
	started := 0
	defer func(key, from string, run func(string) error) {
		release.Key, release.From, startInstaller = key, from, run
	}(release.Key, release.From, startInstaller)
	release.Key, release.From = base64.StdEncoding.EncodeToString(public), server.URL
	startInstaller = func(string) error { started++; return nil }
	v := opened(t, server.URL)
	says := func() bool { return strings.Contains(v.status(), `"install":true`) }

	if !v.updatesItself() {
		t.Error("it is on until the person switches it off")
	}
	if v.installs(true) {
		t.Error("nothing is loaded yet")
	}
	if wait := v.loadNew(); wait != askEvery || loads != 1 {
		t.Fatal(wait, loads)
	}
	if err := v.update(); err != nil || loads != 1 {
		t.Error("a click loads the same file again:", err, loads)
	}

	if _, err := v.Handle("status", nil); err != nil { // there is a window
		t.Fatal(err)
	}
	if !v.installs(false) || started != 0 || says() {
		t.Error("something goes through the VPN:", started)
	}
	if !v.installs(true) || started != 0 || !says() {
		t.Error("the window must do it:", started, v.status())
	}
	if !v.installs(false) || says() {
		t.Error("the moment is over")
	}
	v.asked.Store(time.Now().Add(-2 * windowGone).UnixMilli())
	if !v.installs(true) || started != 1 || says() {
		t.Error("nobody else can do it:", started)
	}

	// the installer has not worked, or this version would not run any more
	if v.loadNew(); loads != 1 {
		t.Error("the same version again")
	}
	if err := v.store.Write(triedFile, "1.3.0 1"); err != nil {
		t.Fatal(err)
	}
	if v.loadNew(); loads != 2 {
		t.Error("a day later it tries again")
	}
	v.rememberTry("1.3.0")
	if v.forgetTry(); !v.triedLately("1.3.0") {
		t.Error("this is still the old version")
	}
	v.Version = "1.3.0"
	if v.forgetTry(); v.triedLately("1.3.0") {
		t.Error("the installer has worked")
	}
	server.Close()
	if wait := v.loadNew(); wait != askAgain {
		t.Error("nobody answers:", wait)
	}
	if err := v.store.Write("state", `{"autoUpdate": false}`); err != nil || v.updatesItself() {
		t.Error("the person does not want it", err)
	}
}

func TestTraffic(t *testing.T) {
	if got := traffic(`{"state": "on", "core": {"upTotal": 5, "downTotal": 7}}`); got != 12 {
		t.Error(got)
	}
	if got := traffic(`{"state": "off", "core": {}}`); got != 0 {
		t.Error(got)
	}
}
