# sing-tun, a changed copy

This is `github.com/metacubex/sing-tun` at `v0.4.30`, which mihomo uses for the interface of the VPN. The licence is in
`LICENSE`. The tests are left out.

**The change:** `Close` and `New` in `tun_windows.go`, in the places marked with "VPN Hub". Windows crashed (the whole
computer, not the app) when the VPN was turned off or switched while other programs were loading something. The
interface went away at the same moment, with their packets still on their way through the driver. Now the routes and the
addresses go first, and the interface half a second later. The rules that block traffic past the VPN stay until the end,
so nothing leaks in between.

How it was measured, on machines with Windows Server 2025 where programs load all the time: without the change 6 of 6
machines were lost, after 2 to 149 switches. With it none of 10 was, about 370 switches on each. There was no memory
dump, so the cause is concluded from what makes the crash go away.

`dns_windows.go` is new. It sets the DNS server of the interface once more for `core/dns_windows.go`: on Windows 11 on ARM
the system missed it after about 4 of 100 starts, and no site opened for half a minute.

To update: copy the version that `go.mod` of mihomo asks for, repeat the change if it is still needed, and run the trial
on Windows (`desktop/trial`), its part "switching while other programs load".
