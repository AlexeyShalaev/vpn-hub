package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestTheFileFitsThePackageAndTheProcessor(t *testing.T) {
	defer func(usual string) { packageKind = usual }(packageKind)
	packageKind = filepath.Join(t.TempDir(), "package")
	files := map[string][]string{
		"amd64": {"vpn-hub.deb", "vpn-hub.deb", "vpn-hub.rpm"},
		"arm64": {"vpn-hub-arm64.deb", "vpn-hub-arm64.deb", "vpn-hub-arm64.rpm"},
	}[runtime.GOARCH]
	if files == nil {
		files = []string{"", "", ""}
	}
	for i, kind := range []string{"", "deb\n", "rpm\n"} { // the packages before this file were all .deb
		if kind != "" {
			if err := os.WriteFile(packageKind, []byte(kind), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := UpdateFiles[System()]; got != files[i] {
			t.Errorf("%q: %s for %s", kind, got, System())
		}
	}
}

func TestEverySystemInstallsWithItsOwnProgram(t *testing.T) {
	for _, one := range []struct {
		file, want string
		has        []string
	}{
		{"/x/vpn-hub.deb", "apt-get", []string{"apt-get", "dnf"}}, // Debian has dnf too, for those who want it
		{"/x/vpn-hub-arm64.rpm", "dnf", []string{"apt-get", "dnf", "zypper"}},
		{"/x/vpn-hub.rpm", "zypper", []string{"zypper"}},
		{"/x/vpn-hub.deb", "", []string{"pacman"}}, // somebody has repacked it
		{"/x/vpn-hub.rpm", "", []string{"apt-get"}},
	} {
		got := installer(one.file, func(name string) bool { return slices.Contains(one.has, name) })
		if one.want == "" {
			if got != nil {
				t.Error(one, got)
			}
			continue
		}
		if !slices.Contains(got, one.want) || got[len(got)-1] != one.file {
			t.Error(one, got)
		}
	}
}
