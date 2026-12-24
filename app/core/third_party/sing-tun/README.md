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

To update: copy the version that `go.mod` of mihomo asks for, repeat the changes if they are still needed, and run the trial
on Windows (`desktop/trial`), its part "switching while other programs load".
