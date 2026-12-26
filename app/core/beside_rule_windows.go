package core

import (
	"errors"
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
func keepNames() error {
	if len(nameRules()["."]) > 0 {
		return errors.New("another VPN has a rule for all names")
	}
	kept := false
	for _, place := range nameRulePlaces {
		rules, err := registry.OpenKey(registry.LOCAL_MACHINE, place, registry.ENUMERATE_SUB_KEYS|registry.CREATE_SUB_KEY)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		names, err := rules.ReadSubKeyNames(-1)
		if err == nil && len(names) > 0 {
			err, kept = writeNameRule(rules), true
		}
		rules.Close()
		if err != nil {
			return err
		}
	}
	if !kept {
		return errors.New("the rules for names are gone")
	}
	return namesMoved()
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
		rule.SetStringValue("GenericDNSServers", TunDNS()), rule.SetDWordValue("ConfigOptions", useTheseServers),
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
		if err := namesMoved(); err != nil {
			note("the DNS service of Windows: %v", err)
		}
	}
}

// namesMoved makes Windows read the rules again.
func namesMoved() error {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(manager)
	name, _ := windows.UTF16PtrFromString("Dnscache")
	service, err := windows.OpenService(manager, name, windows.SERVICE_PAUSE_CONTINUE)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS
	if err := windows.ControlService(service, windows.SERVICE_CONTROL_PARAMCHANGE, &status); err != nil {
		return err
	}
	_, _, _ = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache").Call()
	return nil
}

func isOurNameRule(name string) bool { return strings.EqualFold(name, ourNameRule) }
