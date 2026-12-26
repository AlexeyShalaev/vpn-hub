package core

import (
	"strings"
	"testing"
)

func TestAnotherAddressWhenOursIsTaken(t *testing.T) {
	t.Cleanup(func() { settle(nil) })
	for name, one := range map[string]struct{ taken, address, dns, address6 string }{
		"nothing around":            {"", "172.19.0.1", "172.19.0.2", "fdfe:dcba:9876::1"},
		"ordinary networks":         {"127.0.0.1/8 192.168.1.5/24 fe80::1%eth0/64 172.17.0.1/16 ::1/128", "172.19.0.1", "172.19.0.2", "fdfe:dcba:9876::1"},
		"the same address":          {"172.19.0.1/30", "10.219.0.1", "10.219.0.2", "fdfe:dcba:9876::1"},
		"a network of Docker":       {"192.168.1.5/24 172.19.0.1/16", "10.219.0.1", "10.219.0.2", "fdfe:dcba:9876::1"},
		"a network of Hyper-V":      {"172.19.0.1/20", "10.219.0.1", "10.219.0.2", "fdfe:dcba:9876::1"},
		"a neighbour of it":         {"172.19.16.1/20", "172.19.0.1", "172.19.0.2", "fdfe:dcba:9876::1"},
		"a wide company too":        {"172.19.0.1/16 10.1.2.3/8", "192.168.219.1", "192.168.219.2", "fdfe:dcba:9876::1"},
		"everything":                {"172.16.0.1/12 10.1.2.3/8 192.168.0.1/16", "172.19.0.1", "172.19.0.2", "fdfe:dcba:9876::1"},
		"only IPv6":                 {"fdfe:dcba:9876::1/126", "172.19.0.1", "172.19.0.2", "fdfe:dcba:9877::1"},
		"both, as another sing-box": {"172.19.0.1/30 fdfe:dcba:9876::1/126", "10.219.0.1", "10.219.0.2", "fdfe:dcba:9877::1"},
	} {
		ChooseAddress(one.taken)
		if TunAddress() != one.address || TunDNS() != one.dns || TunAddress6() != one.address6 {
			t.Error(name, TunAddress(), TunDNS(), TunAddress6())
		}
	}
}

func TestARunningInterfaceKeepsItsAddress(t *testing.T) {
	t.Cleanup(func() { running = false; settle(nil) })
	running = true
	ChooseAddress("172.19.0.1/16")
	if TunAddress() != "172.19.0.1" {
		t.Error(TunAddress())
	}
}

func TestTheRulesKnowTheAddress(t *testing.T) {
	t.Cleanup(func() { settle(nil) })
	ChooseAddress("172.19.0.1/16")
	text, err := Build(strings.Replace(hubProfile, `"id": "VPN"`, `"id": "s2"`, 1), `{}`)
	if err != nil || !strings.Contains(text, "IP-CIDR,10.219.0.0/30,REJECT,no-resolve") || strings.Contains(text, "172.19.0") {
		t.Error(err, text)
	}
	if !strings.Contains(Journal(), "another network has the usual address of the VPN interface") {
		t.Error(Journal())
	}
}
