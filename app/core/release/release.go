// Package release checks and loads what the authors have put on the page with the app: installers of the app and the hub
// for a computer. Where a file comes from proves nothing, so only a signed one counts (tool/publish.sh).
package release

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
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// A test build has its own key and place, see desktop/trial/update_test.go.
var (
	Key  = "aWMHSnVuzmesphMJVxWtIN4L2NeorOFoCIBZEbUVNu0="
	From = "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest"
)

// Build is a signed file in app.json.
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

// ErrOld: there is nothing newer.
var ErrOld = errors.New("not newer")

// Check tells why this system, which has the version current, must not install the build.
func (b Build) Check(system, current string) error {
	key, err := base64.StdEncoding.DecodeString(Key)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("this build cannot check updates")
	}
	signature, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil || !ed25519.Verify(key, b.Signed(system), signature) {
		return errors.New("the signature is wrong")
	}
	if !Newer(b.Version, current) {
		return ErrOld
	}
	if b.Size <= 0 || b.Size > 1<<30 {
		return errors.New("the size is wrong")
	}
	return nil
}

// Newer is false also when one of them is not a version.
func Newer(offered, current string) bool {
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

// Opener makes a request in the way of the program that asks.
type Opener func(ctx context.Context, address string) (*http.Response, error)

// List reads which builds are at a place, by the names of the systems. They are not checked yet.
func List(ctx context.Context, open Opener, place string) (map[string]Build, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	answer, err := open(ctx, place+"/app.json")
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	var list struct {
		Builds map[string]Build `json:"builds"`
	}
	return list.Builds, json.NewDecoder(io.LimitReader(answer.Body, 64<<10)).Decode(&list)
}

const silence = time.Minute // a connection that brings nothing for so long is dead

// Load writes the file of a checked build to a new file at path. loaded hears how many percent are there.
func Load(ctx context.Context, open Opener, address, path string, build Build, loaded func(percent int64)) error {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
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
		loaded(size * 100 / build.Size)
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
