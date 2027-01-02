# sing-tun, a changed copy

This is `github.com/metacubex/sing-tun` at `v0.4.30`, which mihomo uses for the interface of the VPN. The licence is in
`LICENSE`. The tests are left out.

**The first change:** `Close` and `New` in `tun_windows.go`, in the places marked with "VPN Hub". Windows crashed (the whole
computer, not the app) when the VPN was turned off or switched while other programs were loading something. The
interface went away at the same moment, with their packets still on their way through the driver. Now the routes and the
addresses go first, and the interface half a second later. The rules that block traffic past the VPN stay until the end,
so nothing leaks in between.

How it was measured, on machines with Windows Server 2025 where programs load all the time: without the change 6 of 6
machines were lost, after 2 to 149 switches. With it none of 10 was, about 370 switches on each. There was no memory
dump, so the cause is concluded from what makes the crash go away.

**The second change:** `dns_windows.go`. It sets the DNS server of the interface once more for `core/dns_windows.go`: on
Windows 11 on ARM the system missed it after about 4 of 100 starts, and no site opened for half a minute.

**The third change:** `allow_dns_windows.go`, and its two calls in `tun_windows.go`. The rules that block DNS past the VPN
also blocked the DNS servers of another VPN on the same computer. `AllowDNS` opens port 53 of the servers named, and closes
it when they are gone. With the port open Windows asks them about all names, so it needs `keepNames` of `core` as well.

**The fourth change:** the routes for a Mac in `tun_rules.go`. WireGuard and others that want all traffic add 0.0.0.0/1 and
128.0.0.0/1. A Mac does not take the same route twice, so ours did not turn on after them. Now 128.0.0.0/1 is two halves.

**The fifth change:** `New` in `tun_darwin.go`, marked with "VPN Hub". Programs that the service started got the interface
with them. The installer of an update is one, and it runs longer than the service: the interface and its routes stayed until
the installer ended, so the new service was refused ("add route: 1.0.0.0/8: file exists") in 130 of 130 updates tried.

**The sixth change:** `lock_windows.go`, a file of its own. The rules of the second change live as long as the interface. These ones stay in
Windows when the service crashes, is replaced, and when the computer starts again: "No internet without the VPN", see
`core/lock.go`. Their provider names the service `VPNHub`, so Windows itself leaves them out when that service is gone.

**The seventh change:** `room` in `tun_windows.go` and the option in `Start` of `stack_gvisor.go`, marked with "VPN Hub". On
Windows a download that a program held back stopped for good or was reset, and others slowed down with it. Two things met:

- The driver frees its ring of 8 MB in order, and Windows keeps packets that a program has not read in it for up to a second.
  Meanwhile everything else soon fills the ring, and packets that found no room were dropped. Now they wait for it.
- The clock of Windows moves in steps of half a millisecond or more, so the answer to a packet often seems to take no time.
  The stack (RACK) then takes everything not yet answered for lost: about 40 of 100 packets went twice. After 15 times it
  gives a connection up without a word, which took 0.2 s instead of minutes when the ring was full. RACK is off on Windows now,
  what is lost is still found by SACK.

How it was measured, with the installed app on Windows Server 2022 and 2025, `curl --limit-rate 10M`, 200 MB, four at a time and
one alone: 0.14.0 broke 12 of 50 downloads. With the change none of 100 broke, and the slowest took 23 s where the limit
allows 20. Before it was up to a minute. Every broken one was in the log of the stack as given up. `core/held_test.go` watches the second thing, the trial both.

**The eighth change:** `dll_windows.go` in `internal/wintun`. `wintun.dll` is loaded from a file next to the service, and from memory
only when there is none. For a library in memory `memmod` puts a Go callback into kernelbase.dll, and Windows calls it while it
loads any other library. The first check of a certificate does that right after the start, and then the service

- died, because Windows wrote its answer to a stack that had moved meanwhile: https://github.com/golang/go/issues/79247, or
- stood still for ever with the VPN on, so the computer had no internet: https://github.com/MetaCubeX/mihomo/issues/3300.

Killing the service of 0.31.0 again and again showed both, on x64 and on ARM, about once in 100 to 250 starts.

To update: copy the version that `go.mod` of mihomo asks for, repeat the changes if they are still needed, and run the trial
on Windows (`desktop/trial`), its part "switching while other programs load".
