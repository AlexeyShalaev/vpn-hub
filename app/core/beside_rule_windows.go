package core

import (
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Where Windows keeps its rules for names (NRPT): those of the computer and those of a company's policy. With a rule in
// the second place it forgets the first one.
var nameRulePlaces = []string{
	`SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`,
	`SOFTWARE\Policies\Microsoft\Windows NT\DNSClient\DnsPolicyConfig`,
}

const ourNameRule = "VPN Hub"

// keepNames leaves all names without a rule of their own to our DNS server alone. Windows asks the servers of all cards
// at once otherwise, and when port 53 of another VPN's server is open, that VPN learns everything a person opens. The
// rule does not survive a restart of the computer, whatever happens to us.
func keepNames() {
	for _, place := range nameRulePlaces {
		rules, err := registry.OpenKey(registry.LOCAL_MACHINE, place, registry.ENUMERATE_SUB_KEYS|registry.CREATE_SUB_KEY)
		if err != nil {
			continue
		}
		names, _ := rules.ReadSubKeyNames(-1)
		if len(names) > 0 && !slices.Contains(names, ourNameRule) {
			if err := writeNameRule(rules); err != nil {
				note("cannot keep the names from the other VPN: %v", err)
			}
		}
		rules.Close()
	}
	namesMoved()
}

func writeNameRule(rules registry.Key) error {
	const volatile = 1
	name, _ := windows.UTF16PtrFromString(ourNameRule)
	var key windows.Handle
	code, _, _ := windows.NewLazySystemDLL("advapi32.dll").NewProc("RegCreateKeyExW").Call(uintptr(rules), uintptr(unsafe.Pointer(name)),
		0, 0, volatile, registry.SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
	if code != 0 {
		return windows.Errno(code)
	}
	rule := registry.Key(key)
	defer rule.Close()
	const useTheseServers = 8
	for _, err := range []error{
		rule.SetDWordValue("Version", 2), rule.SetStringsValue("Name", []string{"."}),
		rule.SetStringValue("GenericDNSServers", TunDNS), rule.SetDWordValue("ConfigOptions", useTheseServers),
	} {
		if err != nil {
			return err
		}
	}
	return nil
}

// FreeNames takes the rule away. The service calls it at its start too: it may have crashed with the VPN on.
func FreeNames() {
	found := false
	for _, place := range nameRulePlaces {
		if registry.DeleteKey(registry.LOCAL_MACHINE, place+`\`+ourNameRule) == nil {
			found = true
		}
	}
	if found {
		namesMoved()
	}
}

// namesMoved makes Windows read the rules again.
func namesMoved() {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return
	}
	defer windows.CloseServiceHandle(manager)
	name, _ := windows.UTF16PtrFromString("Dnscache")
	service, err := windows.OpenService(manager, name, windows.SERVICE_PAUSE_CONTINUE)
	if err != nil {
		note("the DNS service of Windows: %v", err)
		return
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS
	if err := windows.ControlService(service, windows.SERVICE_CONTROL_PARAMCHANGE, &status); err != nil {
		note("the DNS service of Windows: %v", err)
	}
	_, _, _ = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache").Call()
}

func isOurNameRule(name string) bool { return strings.EqualFold(name, ourNameRule) }
