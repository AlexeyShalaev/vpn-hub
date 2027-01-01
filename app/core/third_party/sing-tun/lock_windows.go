package tun

// VPN Hub: this file is not in the original.

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/metacubex/sing-tun/internal/winsys"
	"golang.org/x/sys/windows"
)

// The rules of the interface go away with this process. These ones stay in Windows until OpenInternet removes them, also
// after the computer starts again. Windows drops them itself when the service that they name is not there at its start.

// Passes are those who get through while everything else is closed. This program and the computer itself always do.
type Passes struct {
	Own      uint64         // LUID of the interface of this VPN, 0 while there is none
	Others   []uint64       // of other VPNs, without DNS
	Servers  []netip.Addr   // open completely
	DNS      []netip.Addr   // open for DNS only
	Networks []netip.Prefix // of the home, without DNS
	Address  netip.Addr     // IPv4 of this VPN, or nothing. Packets from it leave only through Own and Others
}

const (
	lockService = "VPNHub"
	lockLimit   = 512 // rules at most
	lockKeeps   = 1   // the flag that a provider, a sublayer or a rule outlives this process

	filterNotFound   = syscall.Errno(0x80320003)
	providerNotFound = syscall.Errno(0x80320005)
	subLayerNotFound = syscall.Errno(0x80320007)
)

// The rules have keys of their own, counted from lockKey(2), so any version of the app finds the rules of another one.
func lockKey(number uint32) windows.GUID {
	return windows.GUID{Data1: 0x6b1d3000 + number, Data2: 0x5f0e, Data3: 0x4d6b, Data4: [8]byte{0x9a, 0x3e, 0x1c, 0x77, 0x40, 0xd2, 0x8e, 0x51}}
}

var (
	lockProvider, lockSubLayer = lockKey(0), lockKey(1)

	conditionFlags     = windows.GUID{Data1: 0x632ce23b, Data2: 0x5167, Data3: 0x435c, Data4: [8]byte{0x86, 0xd7, 0xe9, 0x03, 0x68, 0x4a, 0xa8, 0x0c}}
	conditionLocal     = windows.GUID{Data1: 0xd9ee00de, Data2: 0xc1ef, Data3: 0x4617, Data4: [8]byte{0xbf, 0xe3, 0xff, 0xd8, 0xf5, 0xa0, 0x89, 0x57}}
	layerPacket4       = windows.GUID{Data1: 0x1e5c9fae, Data2: 0x8a84, Data3: 0x4135, Data4: [8]byte{0xa3, 0x31, 0x95, 0x0b, 0x54, 0x22, 0x9e, 0xcd}}
	conditionInterface = windows.GUID{Data1: 0x4cd62a49, Data2: 0x59c3, Data3: 0x4969, Data4: [8]byte{0xb7, 0xf3, 0xbd, 0xa5, 0xd3, 0x28, 0x90, 0xa4}}

	fwpuclnt          = windows.NewLazySystemDLL("fwpuclnt.dll")
	transactionBegin  = fwpuclnt.NewProc("FwpmTransactionBegin0")
	transactionCommit = fwpuclnt.NewProc("FwpmTransactionCommit0")
	transactionAbort  = fwpuclnt.NewProc("FwpmTransactionAbort0")
	providerAdd       = fwpuclnt.NewProc("FwpmProviderAdd0")
	subLayerAdd       = fwpuclnt.NewProc("FwpmSubLayerAdd0")
	filterAdd         = fwpuclnt.NewProc("FwpmFilterAdd0")
	providerRemove    = fwpuclnt.NewProc("FwpmProviderDeleteByKey0")
	subLayerRemove    = fwpuclnt.NewProc("FwpmSubLayerDeleteByKey0")
	filterRemove      = fwpuclnt.NewProc("FwpmFilterDeleteByKey0")
)

// CloseInternet puts these rules in the place of the old ones at once.
func CloseInternet(passes Passes) error {
	app, err := winsys.GetCurrentProcessAppID()
	if err != nil {
		return err
	}
	defer winsys.FwpmFreeMemory0(unsafe.Pointer(&app))
	rules := lockRules(passes, uintptr(unsafe.Pointer(app)))
	return changeLock(func(engine uintptr) error {
		about := winsys.CreateDisplayData("VPN Hub", "no internet without the VPN")
		service, _ := windows.UTF16PtrFromString(lockService)
		provider := struct {
			Key     windows.GUID
			About   winsys.FWPM_DISPLAY_DATA0
			Flags   uint32
			Data    winsys.FWP_BYTE_BLOB
			Service *uint16
		}{Key: lockProvider, About: about, Flags: lockKeeps, Service: service}
		if err := wfp(providerAdd, engine, uintptr(unsafe.Pointer(&provider)), 0); err != nil {
			return err
		}
		subLayer := winsys.FWPM_SUBLAYER0{SubLayerKey: lockSubLayer, DisplayData: about, Flags: lockKeeps, ProviderKey: &lockProvider, Weight: 0xffff}
		if err := wfp(subLayerAdd, engine, uintptr(unsafe.Pointer(&subLayer)), 0); err != nil {
			return err
		}
		if len(rules.list) > lockLimit {
			return fmt.Errorf("%d rules are too many", len(rules.list))
		}
		for i, filter := range rules.list {
			filter.FilterKey = lockKey(uint32(2 + i))
			filter.DisplayData, filter.Flags, filter.ProviderKey, filter.SubLayerKey = about, lockKeeps, &lockProvider, lockSubLayer
			if err := wfp(filterAdd, engine, uintptr(unsafe.Pointer(filter)), 0, 0); err != nil {
				return fmt.Errorf("rule %d: %w", i, err)
			}
		}
		runtime.KeepAlive(rules)
		return nil
	})
}

// OpenInternet removes the rules, also those of a process that is gone.
func OpenInternet() error { return changeLock(func(uintptr) error { return nil }) }

func changeLock(add func(engine uintptr) error) error {
	var engine uintptr
	if err := winsys.FwpmEngineOpen0(nil, winsys.RPC_C_AUTHN_DEFAULT, nil, nil, unsafe.Pointer(&engine)); err != nil {
		return err
	}
	defer func() { _ = winsys.FwpmEngineClose0(engine) }()
	if err := wfp(transactionBegin, engine, 0); err != nil {
		return err
	}
	err := func() error {
		for i := uint32(0); i < lockLimit; i++ {
			key := lockKey(2 + i)
			if err := wfp(filterRemove, engine, uintptr(unsafe.Pointer(&key))); err != nil && err != filterNotFound {
				return err
			}
		}
		if err := wfp(subLayerRemove, engine, uintptr(unsafe.Pointer(&lockSubLayer))); err != nil && err != subLayerNotFound {
			return err
		}
		if err := wfp(providerRemove, engine, uintptr(unsafe.Pointer(&lockProvider))); err != nil && err != providerNotFound {
			return err
		}
		return add(engine)
	}()
	if err == nil {
		err = wfp(transactionCommit, engine)
	}
	if err != nil {
		_ = wfp(transactionAbort, engine)
	}
	return err
}

//go:uintptrescapes
func wfp(proc *windows.LazyProc, args ...uintptr) error {
	if code, _, _ := proc.Call(args...); code != 0 {
		return syscall.Errno(uint32(code))
	}
	return nil
}

type condition = winsys.FWPM_FILTER_CONDITION0

type lockList struct {
	list []*winsys.FWPM_FILTER0
	keep []any // what the conditions point to
}

const dnsPort = 53

// lockRules are read by Windows from the greatest weight down, the first that fits decides.
func lockRules(passes Passes, app uintptr) *lockList {
	rules := &lockList{}
	v4, v6 := winsys.FWPM_LAYER_ALE_AUTH_CONNECT_V4, winsys.FWPM_LAYER_ALE_AUTH_CONNECT_V6
	for _, layer := range []windows.GUID{v4, v6} {
		rules.add(layer, 15, true, is(winsys.FWPM_CONDITION_ALE_APP_ID, winsys.FWP_BYTE_BLOB_TYPE, app))
		loopback := is(conditionFlags, winsys.FWP_UINT32, 1)
		loopback.MatchType = winsys.FWP_MATCH_FLAGS_ALL_SET
		rules.add(layer, 15, true, loopback)
		if passes.Own != 0 {
			rules.add(layer, 14, true, rules.card(passes.Own))
		}
		rules.add(layer, 12, false, port(winsys.FWPM_CONDITION_IP_REMOTE_PORT, dnsPort))
		for _, card := range passes.Others {
			rules.add(layer, 11, true, rules.card(card))
		}
		rules.add(layer, 0, false)
	}
	for _, server := range passes.Servers {
		rules.add(v4, 14, true, rules.address(netip.PrefixFrom(server, server.BitLen())))
	}
	for _, server := range passes.DNS {
		rules.add(v4, 13, true, rules.address(netip.PrefixFrom(server, server.BitLen())), port(winsys.FWPM_CONDITION_IP_REMOTE_PORT, dnsPort))
	}
	for _, network := range passes.Networks {
		if network.Addr().Is4() {
			rules.add(v4, 11, true, rules.address(network))
		} else {
			rules.add(v6, 11, true, rules.address(network))
		}
	}
	for layer, ports := range map[windows.GUID][2]uint16{v4: {68, 67}, v6: {546, 547}} { // DHCP
		rules.add(layer, 11, true, is(winsys.FWPM_CONDITION_IP_PROTOCOL, winsys.FWP_UINT8, uintptr(winsys.IPPROTO_UDP)),
			port(winsys.FWPM_CONDITION_IP_LOCAL_PORT, ports[0]), port(winsys.FWPM_CONDITION_IP_REMOTE_PORT, ports[1]))
	}
	for _, kind := range []uint16{133, 135, 136} { // finding the router and the neighbours
		rules.add(v6, 11, true, is(winsys.FWPM_CONDITION_IP_PROTOCOL, winsys.FWP_UINT8, uintptr(winsys.IPPROTO_ICMPV6)), port(winsys.FWPM_CONDITION_ICMP_TYPE, kind))
	}
	if passes.Address.Is4() {
		// The rules above look at a connection when it starts. One that started inside the VPN goes on through the card of
		// the provider for a moment when the interface is gone after a crash, so its packets are looked at one by one.
		loopback := is(conditionFlags, winsys.FWP_UINT32, 1)
		loopback.MatchType = winsys.FWP_MATCH_FLAGS_ALL_SET
		rules.add(layerPacket4, 15, true, loopback)
		for _, card := range append([]uint64{passes.Own}, passes.Others...) {
			if card != 0 {
				rules.add(layerPacket4, 14, true, rules.card(card))
			}
		}
		from := rules.address(netip.PrefixFrom(passes.Address, 32))
		from.FieldKey = conditionLocal
		rules.add(layerPacket4, 0, false, from)
	}
	return rules
}

func (l *lockList) add(layer windows.GUID, weight uint8, permit bool, conditions ...condition) {
	filter := &winsys.FWPM_FILTER0{LayerKey: layer}
	filter.Action.Type = winsys.FWP_ACTION_BLOCK
	if permit {
		filter.Action.Type = winsys.FWP_ACTION_PERMIT
	}
	filter.Weight.Type, filter.Weight.Value = winsys.FWP_UINT8, uintptr(weight)
	if len(conditions) > 0 {
		filter.NumFilterConditions, filter.FilterCondition = uint32(len(conditions)), &conditions[0]
	}
	l.list = append(l.list, filter)
}

func (l *lockList) card(luid uint64) condition {
	value := &luid
	l.keep = append(l.keep, value)
	return is(conditionInterface, winsys.FWP_UINT64, uintptr(unsafe.Pointer(value)))
}

func (l *lockList) address(network netip.Prefix) condition {
	if ip := network.Addr(); ip.Is4() {
		raw := ip.As4()
		value := &struct{ Address, Mask uint32 }{binary.BigEndian.Uint32(raw[:]), ^uint32(0) << (32 - network.Bits())}
		l.keep = append(l.keep, value)
		return is(winsys.FWPM_CONDITION_IP_REMOTE_ADDRESS, winsys.FWP_V4_ADDR_MASK, uintptr(unsafe.Pointer(value)))
	}
	value := &struct {
		Address [16]byte
		Bits    uint8
	}{network.Addr().As16(), uint8(network.Bits())}
	l.keep = append(l.keep, value)
	return is(winsys.FWPM_CONDITION_IP_REMOTE_ADDRESS, winsys.FWP_V6_ADDR_MASK, uintptr(unsafe.Pointer(value)))
}

func is(field windows.GUID, kind uint32, value uintptr) condition {
	return condition{FieldKey: field, MatchType: winsys.FWP_MATCH_EQUAL, ConditionValue: winsys.FWP_CONDITION_VALUE0{Type: kind, Value: value}}
}

func port(field windows.GUID, number uint16) condition {
	return is(field, winsys.FWP_UINT16, uintptr(number))
}
