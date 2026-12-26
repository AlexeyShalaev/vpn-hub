//go:build !android

package core

import "testing"

func TestPlaceOnLinux(t *testing.T) {
	const head = "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"
	ours := ownCard + "\t00000000\t0100A8C0\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
	const theirs = "eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" // 192.168.1.1
	const near = "IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.1      0x1         0x2         02:00:00:00:00:01     *        eth0\n"
	for _, one := range []struct {
		routes, near string
		servers      []string
		want         string
	}{
		{head + ours + theirs, near, []string{"192.0.2.53"}, "192.168.1.1 02:00:00:00:00:01 192.0.2.53"},
		{head + theirs, "", nil, "192.168.1.1"},
		{head + ours, near, nil, ""},
		{"", "", nil, ""},
	} {
		if got := placeIn(one.routes, one.near, one.servers); got != one.want {
			t.Errorf("%q, want %q", got, one.want)
		}
	}
}
