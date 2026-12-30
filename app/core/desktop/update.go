package desktop

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

// The service installs new versions itself: a person gives one click, not the password of an administrator. It
// runs with all rights, so where a file comes from proves nothing. It takes only a file that the authors have
// signed (tool/publish.sh), and only a newer one than itself.
var (
	// A test build has its own key and place, see trial/update_test.go.
	updateKey  = "aWMHSnVuzmesphMJVxWtIN4L2NeorOFoCIBZEbUVNu0="
	updateFrom = "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest"
)

// UpdateFiles are the names of the installers on the page with the releases, see System. The versions up to 0.24 know only
// the first three, so these stay what they are.
var UpdateFiles = map[string]string{
	"windows": "vpn-hub-setup.exe", "macos": "vpn-hub.pkg", "linux": "vpn-hub.deb",
	"linux-arm64": "vpn-hub-arm64.deb", "linux-rpm": "vpn-hub.rpm", "linux-arm64-rpm": "vpn-hub-arm64.rpm",
}

// Build is a signed installer in app.json.
type Build struct {
	Version   string `json:"version"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

// Signed is the text under the signature. The system is in it, or a file for one could be offered to another.
func (b Build) Signed(system string) []byte {
	return fmt.Appendf(nil, "vpn-hub update\n%s\n%s\n%d\n%s\n", system, b.Version, b.Size, b.SHA256)
}

// Check tells why this system, with this version of the app, must not install the build.
func (b Build) Check(system, current string) error {
	key, err := base64.StdEncoding.DecodeString(updateKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("this build cannot check updates")
	}
	signature, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil || !ed25519.Verify(key, b.Signed(system), signature) {
		return errors.New("the signature is wrong")
	}
	if !newer(b.Version, current) {
		return errOld
	}
	if b.Size <= 0 || b.Size > 1<<30 {
		return errors.New("the size is wrong")
	}
	return nil
}

var errOld = errors.New("not newer")

func newer(offered, current string) bool {
	a, b := numbers(offered), numbers(current)
	if a == nil || b == nil {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func numbers(version string) []int {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil
		}
		out[i] = n
	}
	return out
}

// places are where new versions are, in the order of asking: GitHub is closed in some networks, and a hub since
// 0.19 hands out the same files.
func (v *VPN) places() []string {
	places := []string{updateFrom}
	if st, err := v.store.State(); err == nil {
		if h, ok := st.Hub(st.Active); ok {
			places = append(places, h.URL+"/api/v1/client/files")
		}
	}
	return places
}

// offer finds a newer version. Nothing but the request itself tells anything about the person.
func (v *VPN) offer() (build Build, place string, err error) {
	if UpdateFiles[System()] == "" {
		return build, "", errOld // somebody has built it for a processor that we have no package for
	}
	err = errors.New("nobody answers")
	for _, place := range v.places() {
		var list struct {
			Builds map[string]Build `json:"builds"`
		}
		text, e := loadText(place + "/app.json")
		if e != nil {
			continue
		}
		if e := json.Unmarshal(text, &list); e != nil {
			continue
		}
		build, ok := list.Builds[System()]
		if !ok {
			return build, "", errOld
		}
		if err = build.Check(System(), v.Version); err == nil || errors.Is(err, errOld) {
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
	if !hub.AllowedAddress(address) {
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

func loadText(address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	answer, err := open(ctx, address)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	return io.ReadAll(io.LimitReader(answer.Body, 64<<10))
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
	err = v.loadFile(place+"/"+name, file, build)
	if err != nil {
		_ = os.RemoveAll(dir)
		log.Printf("version %s is not loaded: %v", build.Version, err)
		return err
	}
	log.Printf("version %s is loaded", build.Version)
	v.ready, v.readyVersion = file, build.Version
	return nil
}

const silence = time.Minute // a connection that brings nothing for so long is dead

func (v *VPN) loadFile(address, path string, build Build) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	answer, err := open(ctx, address)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	quiet := time.AfterFunc(silence, cancel)
	defer quiet.Stop()
	hash, size, part := sha256.New(), int64(0), make([]byte, 128<<10)
	for {
		n, err := answer.Body.Read(part)
		if size += int64(n); size > build.Size {
			return errors.New("the file is too long")
		}
		hash.Write(part[:n])
		if _, e := file.Write(part[:n]); e != nil {
			return e
		}
		quiet.Reset(silence)
		v.loaded.Store(size * 100 / build.Size)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if size != build.Size || hex.EncodeToString(hash.Sum(nil)) != build.SHA256 {
		return errors.New("the file is not the one that was signed")
	}
	return file.Sync()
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
