# amneziawg-go, a changed copy

This is `github.com/metacubex/amneziawg-go` at `0c1c6f40ecd7`, which mihomo uses for AmneziaWG. The licence is in
`LICENSE`. The tests are left out.

**The change:** `RoutineReadFromTUN` in `device/send.go`. The goroutine starts before the settings of the connection
are there, so it waits for the first packet with the wrong place for it (S4 is still 0). The server then does not
understand that packet. It is usually the first question to DNS, and the VPN seemed dead for the first five seconds.

To update: copy the version that `go.mod` of mihomo asks for, repeat the change if it is still needed, and run
`TestFirstPacketOfAmnezia` in `app/core`.
