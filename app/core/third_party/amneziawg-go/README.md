# amneziawg-go, a changed copy

This is `github.com/metacubex/amneziawg-go` at `0c1c6f40ecd7`, which mihomo uses for AmneziaWG. The licence is in
`LICENSE`. The tests are left out.

**The change:** `RoutineReadFromTUN` in `device/send.go`, in two places marked with "VPN Hub". The first packet of a
connection was often lost. It is usually a question to DNS, and the VPN seemed dead for the first five seconds.

1. The goroutine starts before the settings of the connection are there, so it waited for the first packet with the
   wrong place for it (S4 is still 0). The server did not understand that packet.
2. The packet can come while the device is still going up. It was thrown away, now it waits for that.

To update: copy the version that `go.mod` of mihomo asks for, repeat the change if it is still needed, and run
`TestFirstPacketOfAmnezia` in `app/core`.
