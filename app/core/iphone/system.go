//go:build darwin

package iphone

/*
#include <arpa/inet.h>
#include <dlfcn.h>
#include <net/if.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <TargetConditionals.h>
#if TARGET_OS_IPHONE
#include <os/proc.h>
static uint64_t memory_left(void) { return os_proc_available_memory(); }
#else
static uint64_t memory_left(void) { return 0; }
#endif

// The beginning of what dns_configuration_copy gives, from dnsinfo.h of Apple (configd). `scutil --dns` shows the same.
// An iPhone has no other way to learn the DNS servers of the network while a VPN is on.
#pragma pack(4)
#define POINTER(type, name) union { type name; uint64_t _##name; }
typedef struct {
	POINTER(char *, domain);
	int32_t n_nameserver;
	POINTER(struct sockaddr **, nameserver);
	uint16_t port;
	int32_t n_search;
	POINTER(char **, search);
	int32_t n_sortaddr;
	POINTER(void **, sortaddr);
	POINTER(char *, options);
	uint32_t timeout;
	uint32_t search_order;
	uint32_t if_index;
} resolver_t;
typedef struct {
	int32_t n_resolver;
	POINTER(resolver_t **, resolver);
	int32_t n_scoped_resolver;
	POINTER(resolver_t **, scoped_resolver);
} config_t;
#pragma pack()

static void add(resolver_t *from, char *out, size_t size) {
	for (int i = 0; from && i < from->n_nameserver; i++) {
		struct sockaddr *at = from->nameserver[i];
		char text[INET_ADDRSTRLEN];
		if (!at || at->sa_family != AF_INET || !inet_ntop(AF_INET, &((struct sockaddr_in *)at)->sin_addr, text, sizeof text))
			continue;
		size_t used = strlen(out);
		snprintf(out + used, size - used, "%s ", text);
	}
}

// The IPv4 servers that belong to one network card, or the common ones when the card has none of its own.
static void network_dns(const char *card, char *out, size_t size) {
	out[0] = 0;
	config_t *(*copy)(void) = dlsym(RTLD_DEFAULT, "dns_configuration_copy");
	void (*drop)(config_t *) = dlsym(RTLD_DEFAULT, "dns_configuration_free");
	config_t *config = copy && drop ? copy() : NULL;
	if (!config) return;
	unsigned index = if_nametoindex(card);
	for (int i = 0; index && i < config->n_scoped_resolver; i++)
		if (config->scoped_resolver[i]->if_index == index) add(config->scoped_resolver[i], out, size);
	if (!out[0] && config->n_resolver > 0) add(config->resolver[0], out, size);
	drop(config);
}
*/
import "C"

import (
	"errors"
	"slices"
	"strings"
	"unsafe"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"golang.org/x/sys/unix"
)

// publicDNS answers when the servers of the network cannot be learned. Only the sites past the VPN are asked there.
var publicDNS = []string{"77.88.8.8", "8.8.8.8"}

// networkDNS gives the DNS servers of the network that the phone is in. The VPN itself is never among them.
func networkDNS(card string) []string {
	name := C.CString(card)
	defer C.free(unsafe.Pointer(name))
	var out [512]C.char
	C.network_dns(name, &out[0], C.size_t(len(out)))
	servers := []string{}
	for _, server := range strings.Fields(C.GoString(&out[0])) {
		if server != core.TunDNS() && !slices.Contains(servers, server) {
			servers = append(servers, server)
		}
	}
	if len(servers) == 0 {
		return publicDNS
	}
	return servers
}

// memoryLeft is how much this process may still take before the system ends it, zero when unknown.
func memoryLeft() uint64 { return uint64(C.memory_left()) }

// tunnel finds the interface that the system has made for this process. It gives no other way to it.
func tunnel() (int, error) {
	info := &unix.CtlInfo{}
	copy(info.Name[:], "com.apple.net.utun_control")
	for fd := range 1024 {
		at, err := unix.Getpeername(fd)
		if err != nil {
			continue
		}
		control, ok := at.(*unix.SockaddrCtl)
		if !ok {
			continue
		}
		if info.Id == 0 && unix.IoctlCtlInfo(fd, info) != nil {
			continue
		}
		if control.ID == info.Id {
			return fd, nil
		}
	}
	return 0, errors.New("no VPN interface")
}
