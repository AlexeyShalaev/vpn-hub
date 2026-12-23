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
	"runtime"
	"testing"
)

func TestOnlySignedAndNewerVersionsAreInstalled(t *testing.T) {
	if runtime.GOOS == "linux" && runtime.GOARCH != "amd64" {
		t.Skip("there is no package for it")
	}
	public, private, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	installer, served := []byte("the new version"), []byte(nil)
	build := func(signer ed25519.PrivateKey, system, version string) Build {
		hash := sha256.Sum256(installer)
		b := Build{Version: version, Size: int64(len(installer)), SHA256: hex.EncodeToString(hash[:])}
		b.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(signer, b.Signed(system)))
		return b
	}
	var offered Build
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app.json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"windows": "9.9.9", "builds": map[string]Build{system(): offered}})
			return
		}
		_, _ = w.Write(served)
	}))
	defer server.Close()
	defer func(key, from string) { updateKey, updateFrom = key, from }(updateKey, updateFrom)
	updateKey, updateFrom = base64.StdEncoding.EncodeToString(public), server.URL
	v := opened(t, server.URL)
	v.Version = "0.6.0"

	changed := build(private, system(), "0.6.1")
	changed.Version = "0.7.0"
	other := "windows"
	if system() == other {
		other = "linux"
	}
	for name, one := range map[string]struct {
		build  Build
		served string
		good   bool
	}{
		"good":                      {build(private, system(), "0.6.1"), "the new version", true},
		"a signature of a stranger": {build(stranger, system(), "0.6.1"), "the new version", false},
		"for another system":        {build(private, other, "0.6.1"), "the new version", false},
		"another version":           {changed, "the new version", false},
		"older":                     {build(private, system(), "0.5.9"), "the new version", false},
		"the same":                  {build(private, system(), "0.6.0"), "the new version", false},
		"no signature":              {Build{Version: "0.6.1", Size: 15}, "the new version", false},
		"another file":              {build(private, system(), "0.6.1"), "the bad version", false},
		"a longer file":             {build(private, system(), "0.6.1"), "the new version and more", false},
		"a shorter file":            {build(private, system(), "0.6.1"), "the new", false},
	} {
		offered, served = one.build, []byte(one.served)
		err := v.update()
		if (err == nil) != one.good || (v.ready != "") != one.good {
			t.Errorf("%s: %v, ready %q", name, err, v.ready)
		}
		left, e := os.ReadFile(filepath.Join(v.updateDir(), UpdateFiles[runtime.GOOS]))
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
	offered = build(private, system(), "0.5.9")
	if version, err := v.Handle("offer", nil); err != nil || version != "" {
		t.Error("an old version is no news:", version, err)
	}
	offered = build(private, system(), "0.10.0")
	if version, err := v.Handle("offer", nil); err != nil || version != "0.10.0" {
		t.Error(version, err)
	}
	server.Close()
	if _, err := v.Handle("offer", nil); err == nil || errors.Is(err, errOld) {
		t.Error("nobody answers:", err)
	}
}
