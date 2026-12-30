package desktop

import (
	"os"
	"testing"
)

func TestWhoMayUseTheSwitch(t *testing.T) {
	for uid, want := range map[uint32]bool{0: true, 1000: true, 33: false, 999: false, 60001: true, 61184: false, 65534: false, 1200000001: true} {
		if uint32(os.Geteuid()) != uid && isPerson(uid) != want {
			t.Error(uid)
		}
	}
}
