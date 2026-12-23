package core

import (
	"encoding/json"
	"net/netip"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"golang.org/x/net/publicsuffix"
)

type open struct {
	ID    string `json:"id"`
	Site  string `json:"site"` // a whole site (example.co.uk) or an address
	Way   string `json:"way"`  // "DIRECT" past the VPN, "REJECT" refused, or the "server id/protocol id" in use
	Bytes int64  `json:"bytes"`
}

// Connections lists as JSON what is open right now, for the screen that shows which way a site goes. It is
// written down nowhere, and the core forgets a connection as soon as it is closed.
func Connections() string {
	all := []open{}
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		info := c.Info()
		if len(info.Chain) == 0 || info.Metadata == nil || info.Metadata.Type == C.INNER { // the core's own checks
			return true
		}
		host := info.Metadata.RuleHost()
		if host == "" {
			host = info.Metadata.String()
		}
		all = append(all, open{c.ID(), site(host), info.Chain[0], info.UploadTotal.Load() + info.DownloadTotal.Load()})
		return true
	})
	text, _ := json.Marshal(all)
	return string(text)
}

func site(host string) string {
	if _, err := netip.ParseAddr(host); err == nil {
		return host
	}
	if whole, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return whole
	}
	return host
}
