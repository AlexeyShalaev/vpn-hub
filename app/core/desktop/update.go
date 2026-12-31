package desktop

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

// The service installs new versions itself: a person gives one click, not the password of an administrator. It
// runs with all rights, so it takes only a file that the authors have signed, and only a newer one than itself, see
// release.go.

// UpdateFiles are the names of the installers on the page with the releases, see System. The versions up to 0.24 know only
// the first three, so these stay what they are.
var UpdateFiles = map[string]string{
	"windows": "vpn-hub-setup.exe", "macos": "vpn-hub.pkg", "linux": "vpn-hub.deb",
	"linux-arm64": "vpn-hub-arm64.deb", "linux-rpm": "vpn-hub.rpm", "linux-arm64-rpm": "vpn-hub-arm64.rpm",
}

// places are where new versions are, in the order of asking: GitHub is closed in some networks, and a hub since
// 0.19 hands out the same files.
func (v *VPN) places() []string {
	places := []string{release.From}
	if st, err := v.store.State(); err == nil {
		if h, ok := st.Hub(st.Active); ok {
			places = append(places, v.store.At(h)+"/api/v1/client/files")
		}
	}
	return places
}

// offer finds a newer version. Nothing but the request itself tells anything about the person.
func (v *VPN) offer() (build release.Build, place string, err error) {
	if UpdateFiles[System()] == "" {
		return build, "", release.ErrOld // somebody has built it for a processor that we have no package for
	}
	err = errors.New("nobody answers")
	for _, place := range v.places() {
		builds, e := release.List(context.Background(), open, place)
		if e != nil {
			continue
		}
		build, ok := builds[System()]
		if !ok {
			return build, "", release.ErrOld
		}
		if err = build.Check(System(), v.Version); err == nil || errors.Is(err, release.ErrOld) {
			return build, place, err
		}
		log.Printf("the list of versions: %v", err)
	}
	return build, "", err
}

// packageKind is written by tool/build_linux.sh. Old packages have no such file, they are all .deb.
var packageKind = "/opt/vpn-hub/package"

// System is the name of this system in app.json, the same as in lib/update.dart. On Linux the processor and the kind
// of the package belong to it: the signature then holds for no other one.
func System() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "linux":
		name := "linux"
		if runtime.GOARCH != "amd64" {
			name += "-" + runtime.GOARCH
		}
		if kind, _ := os.ReadFile(packageKind); strings.TrimSpace(string(kind)) == "rpm" {
			name += "-rpm"
		}
		return name
	}
	return runtime.GOOS
}

func open(ctx context.Context, address string) (*http.Response, error) {
	if !core.AllowedAddress(address) {
		return nil, errors.New("https is needed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: core.Dial, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
		DisableKeepAlives: true,
	}}
	answer, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode != http.StatusOK {
		answer.Body.Close()
		return nil, errors.New(answer.Status)
	}
	return answer, nil
}

// updateDir is as closed as the rest of the files of the service: nobody can change the file after the check.
func (v *VPN) updateDir() string { return filepath.Join(filepath.Dir(v.home), "update") }

// forgetInstaller deletes the installer that has brought this version. At the start it may still be running.
func (v *VPN) forgetInstaller() {
	if !v.updating.TryLock() {
		return
	}
	defer v.updating.Unlock()
	if v.ready == "" {
		_ = os.RemoveAll(v.updateDir())
	}
}

// update loads the new version and checks it. install then runs it, after the window has prepared for its end.
// When it is loading already, a click waits for that.
func (v *VPN) update() error {
	v.updating.Lock()
	defer v.updating.Unlock()
	defer v.loaded.Store(-1)
	v.loaded.Store(0)
	build, place, err := v.offer()
	if err == nil && v.ready != "" && v.readyVersion == build.Version {
		return nil
	}
	v.ready = ""
	if err != nil {
		return err
	}
	dir := v.updateDir()
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	name := UpdateFiles[System()]
	file := filepath.Join(dir, name)
	err = release.Load(context.Background(), open, place+"/"+name, file, build, v.loaded.Store)
	if err != nil {
		_ = os.RemoveAll(dir)
		log.Printf("version %s is not loaded: %v", build.Version, err)
		return err
	}
	log.Printf("version %s is loaded", build.Version)
	v.ready, v.readyVersion = file, build.Version
	return nil
}

var startInstaller = runInstaller

// install starts the installer, which ends this service and starts the new one.
func (v *VPN) install() error {
	if !v.updating.TryLock() {
		return errors.New("it is loading")
	}
	defer v.updating.Unlock()
	if v.ready == "" {
		return errors.New("nothing is loaded")
	}
	file := v.ready
	v.ready = ""
	v.suits.Store(false)
	v.rememberTry(v.readyVersion)
	log.Printf("installing %s", filepath.Base(file))
	return startInstaller(file)
}
