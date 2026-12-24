package tun

// VPN Hub: this file is not in the original.

import (
	"encoding/binary"
	"net/netip"
	"sync"
	"syscall"

	"github.com/metacubex/sing-tun/internal/winsys"
	"golang.org/x/sys/windows"
)

// The rules that close port 53 past the VPN live in the session of the interface.
var openDNS struct {
	sync.Mutex
	engine   uintptr
	subLayer windows.GUID
	servers  []netip.Addr
	filters  []uint64
}

var filterDelete = windows.NewLazySystemDLL("fwpuclnt.dll").NewProc("FwpmFilterDeleteById0")

// AllowDNS lets all programs ask these DNS servers past the VPN, and no others. Windows itself asks the servers of
// another VPN when that VPN has set a rule for its names (NRPT).
func AllowDNS(servers []netip.Addr) error {
	openDNS.Lock()
	defer openDNS.Unlock()
	openDNS.servers = servers
	return applyDNS()
}

func startDNS(engine uintptr, subLayer windows.GUID) error {
	openDNS.Lock()
	defer openDNS.Unlock()
	openDNS.engine, openDNS.subLayer, openDNS.filters = engine, subLayer, nil
	return applyDNS()
}

// stopDNS is for the end of the session, which takes its rules with it. Another interface may have its own by then.
func stopDNS(engine uintptr) {
	openDNS.Lock()
	defer openDNS.Unlock()
	if openDNS.engine == engine {
		openDNS.engine, openDNS.filters = 0, nil
	}
}

func applyDNS() error {
	if openDNS.engine == 0 {
		return nil
	}
	for _, id := range openDNS.filters {
		_, _, _ = syscall.SyscallN(filterDelete.Addr(), openDNS.engine, uintptr(id))
	}
	openDNS.filters = nil
	for _, server := range openDNS.servers {
		if !server.Is4() {
			continue
		}
		address := server.As4()
		conditions := make([]winsys.FWPM_FILTER_CONDITION0, 2)
		conditions[0].FieldKey = winsys.FWPM_CONDITION_IP_REMOTE_ADDRESS
		conditions[0].MatchType = winsys.FWP_MATCH_EQUAL
		conditions[0].ConditionValue.Type = winsys.FWP_UINT32
		conditions[0].ConditionValue.Value = uintptr(binary.BigEndian.Uint32(address[:]))
		conditions[1].FieldKey = winsys.FWPM_CONDITION_IP_REMOTE_PORT
		conditions[1].MatchType = winsys.FWP_MATCH_EQUAL
		conditions[1].ConditionValue.Type = winsys.FWP_UINT16
		conditions[1].ConditionValue.Value = uintptr(uint16(53))

		filter := winsys.FWPM_FILTER0{}
		filter.FilterCondition = &conditions[0]
		filter.NumFilterConditions = uint32(len(conditions))
		filter.DisplayData = winsys.CreateDisplayData(TunnelType, "allow dns of another vpn")
		filter.SubLayerKey = openDNS.subLayer
		filter.LayerKey = winsys.FWPM_LAYER_ALE_AUTH_CONNECT_V4
		filter.Action.Type = winsys.FWP_ACTION_PERMIT
		filter.Weight.Type = winsys.FWP_UINT8
		filter.Weight.Value = uintptr(12) // before the rule that closes the port
		var id uint64
		if err := winsys.FwpmFilterAdd0(openDNS.engine, &filter, 0, &id); err != nil {
			return err
		}
		openDNS.filters = append(openDNS.filters, id)
	}
	return nil
}
