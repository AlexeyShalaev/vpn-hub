# sing-tun, a changed copy

This is `github.com/metacubex/sing-tun` at `v0.4.30`, which mihomo uses for the interface of the VPN. The licence is in
`LICENSE`. The tests are left out.

**The change:** `Close` and `New` in `tun_windows.go`, in the places marked with "VPN Hub". Windows crashed (the whole
computer, not the app) when the VPN was turned off or switched while other programs were loading something. The
interface went away at the same moment, with their packets still on their way through the driver. Now the routes and the
addresses go first, and the interface half a second later. The rules that block traffic past the VPN stay until the end,
so nothing leaks in between.

How it was measured, on machines with Windows where four programs load all the time: without the change 6 of 6 machines
were lost within 2 to 149 switches, with it none of them in 180 switches each.

To update: copy the version that `go.mod` of mihomo asks for, repeat the change if it is still needed, and run the trial
on Windows (`desktop/trial`), its part "switching while other programs load".
