package athome

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
	"github.com/klauspost/compress/zstd"
)

// system is the name of the packed hub for this computer among the builds.
const system = "computer-" + runtime.GOOS + "-" + runtime.GOARCH

const room = 2 << 30 // no packed hub takes more

func fetch(ctx context.Context, address string) (*http.Response, error) {
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	answer, err := http.DefaultClient.Do(ask)
	if err == nil && answer.StatusCode != http.StatusOK {
		_ = answer.Body.Close()
		err = fmt.Errorf("%s: HTTP %d", ask.URL.Host, answer.StatusCode)
	}
	return answer, err
}

// newest is a build that is newer than the version we have, or nothing.
func newest(ctx context.Context, current string) (*release.Build, error) {
	builds, err := release.List(ctx, fetch, release.From)
	if err != nil {
		return nil, trouble("load", err.Error())
	}
	build, ok := builds[system]
	if !ok {
		return nil, trouble("system", system)
	}
	switch err := build.Check(system, cmp.Or(current, "0.0.0")); {
	case errors.Is(err, release.ErrOld):
		return nil, nil
	case err != nil:
		return nil, trouble("file", err.Error())
	}
	return &build, nil
}

// install brings the newest program and makes it the one that runs. The old one stays until the new one has started.
func (h *Home) install(ctx context.Context, s *settings) error {
	h.tell(State{Stage: "loading", Step: "file", Version: s.Version})
	build, err := newest(ctx, s.Version)
	if build == nil {
		return err
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		return err
	}
	file, fresh := h.path("loading"), h.path("unpacking")
	for _, left := range []string{file, fresh} {
		if err := os.RemoveAll(left); err != nil {
			return err
		}
		defer os.RemoveAll(left)
	}
	last := int64(0)
	step := func(name string) func(int64) {
		return func(percent int64) {
			if percent != last {
				last = percent
				h.tell(State{Stage: "loading", Step: name, Percent: percent, Version: s.Version})
			}
		}
	}
	if err := release.Load(ctx, fetch, release.From+"/vpn-hub-"+system+".tar.zst", file, *build, step("file")); err != nil {
		return known(err, "load")
	}
	if err := unpack(ctx, file, fresh, step("unpack")); err != nil {
		return known(err, "unpack")
	}
	inside, err := os.ReadFile(filepath.Join(fresh, "VERSION"))
	if version := strings.TrimSpace(string(inside)); err != nil || version != build.Version {
		return trouble("file", fmt.Sprintf("%q is inside of %s", version, build.Version))
	}
	place := h.program(build.Version)
	if err := os.RemoveAll(place); err != nil { // of a try that was cut off
		return known(err, "unpack")
	}
	if err := rename(fresh, place); err != nil {
		return known(err, "unpack")
	}
	s.Before, s.Version = s.Version, build.Version
	return h.save(*s)
}

func (h *Home) program(version string) string { return h.path("program-" + version) }

// tidy removes the programs that nobody needs any more.
func (h *Home) tidy(s settings) {
	all, _ := filepath.Glob(h.path("program-*"))
	for _, one := range all {
		if one != h.program(s.Version) && one != h.program(s.Before) {
			_ = os.RemoveAll(one)
		}
	}
}

// counted knows how much has been read. The file must not be asked: it is read ahead at the same time, and on macOS even
// such a question can move the place where the next part is taken from.
type counted struct {
	io.Reader
	at atomic.Int64
}

func (c *counted) Read(to []byte) (int, error) {
	n, err := c.Reader.Read(to)
	c.at.Add(int64(n))
	return n, err
}

// unpack writes a .tar.zst to a new folder. Nothing in it can get out of that folder.
func unpack(ctx context.Context, file, to string, done func(percent int64)) error {
	packed, err := os.Open(file)
	if err != nil {
		return err
	}
	defer packed.Close()
	info, err := packed.Stat()
	if err != nil {
		return err
	}
	read := &counted{Reader: packed}
	open, err := zstd.NewReader(read, zstd.WithDecoderMaxWindow(128<<20))
	if err != nil {
		return err
	}
	defer open.Close()
	if err := os.Mkdir(to, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	archive, left := tar.NewReader(open), int64(room)
	for {
		one, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return err
		}
		if left -= one.Size; left < 0 {
			return errors.New("the hub is too big")
		}
		done(read.at.Load() * 100 / max(1, info.Size()))
		name := path.Clean(one.Name)
		if name == "." {
			continue
		}
		switch one.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			err = write(root, name, one, archive)
		case tar.TypeSymlink:
			if err = root.MkdirAll(path.Dir(name), 0o755); err == nil {
				err = root.Symlink(one.Linkname, name)
			}
		default:
			err = fmt.Errorf("%s: unexpected type %q", name, one.Typeflag)
		}
		if err != nil {
			return err
		}
	}
}

func write(root *os.Root, name string, one *tar.Header, from io.Reader) error {
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if one.Mode&0o100 != 0 {
		mode = 0o755
	}
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, from)
	return errors.Join(err, file.Close())
}
