package core

import (
	"net/netip"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// wayOf tells what the core does with a connection to a site or to a bare address.
func wayOf(t *testing.T, settings string) func(to string) string {
	t.Helper()
	return wayAt(t, t.TempDir(), settings)
}

func wayAt(t *testing.T, home, settings string) func(to string) string {
	t.Helper()
	text, err := Build(strings.Replace(hubProfile, `"id": "VPN"`, `"id": "s2"`, 1), settings)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parse(t.TempDir(), text)
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range cfg.RuleProviders {
		if err := provider.Initial(); err != nil {
			t.Fatal(err)
		}
	}
	for _, list := range guardLists {
		cfg.RuleProviders[list] = guardRule{list}
	}
	for _, one := range needRules {
		cfg.RuleProviders[one.list] = one
	}
	tunnel.UpdateRules(cfg.Rules, cfg.SubRules, cfg.RuleProviders)
	Guard(home, settings)
	t.Cleanup(leaveGuard)
	return func(to string) string {
		m := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstPort: 443, Host: to}
		if address, err := netip.ParseAddr(to); err == nil {
			m.Host, m.DstIP = "", address
		}
		for _, rule := range cfg.Rules {
			if found, way := rule.Match(m, C.RuleMatchHelper{}); found {
				return way
			}
		}
		return ""
	}
}

func TestRussianSitesGoPastTheVPN(t *testing.T) {
	way := wayOf(t, `{"lists": ["banks", "gov", "ru"], "sites": ["mine.example"], "inside": ["lenta.ru", "gosuslugi.ru"]}`)
	for want, sites := range map[string][]string{
		"DIRECT": {
			"online.sberbank.ru", "sberbank.com", "nalog.gov.ru", "xn--d1abbgf6aiiy.xn--p1ai", "any.shop.ru", "old.su", "mine.example",
			"vk.com", "sun9-1.userapi.com", "vkuser.net", "yandex.com", "yastatic.net", "storage.yandexcloud.net", "ok.ru", "i.mycdn.me",
			"www.ozon.ru", "ir.ozone.ru", "cdn1.ozonusercontent.com", "www.wildberries.ru", "basket-01.wbbasket.ru", "www.avito.ru", "00.img.avito.st",
			"api.oneme.ru", "web.max.ru", "1cfresh.com", "login.1c.ru", "online.sbis.ru", "dodopizza.com", "2gis.com", "www.tbank.ru", "www.tinkoff.ru",
			"87.240.129.133", "77.88.55.88",
		},
		groupTop: {
			"youtube.com", "www.instagram.com", "example.com", "vk.com.example.org", "1.1.1.1", "142.250.74.46",
			"theins.ru", "www.theins.ru", "novayagazeta.ru", "rutracker.ru", "tvrain.ru", "jut.su", // blocked in Russia
			"m.lenta.ru", "gosuslugi.ru", // taken back by the person
		},
	} {
		for _, site := range sites {
			if got := way(site); got != want {
				t.Errorf("%s: %s", site, got)
			}
		}
	}
	for site, want := range map[string]string{ // the terminal has to know it without the core
		"vk.com": "ru", "sun9-1.userapi.com": "ru", "any.shop.ru": "ru", "online.sberbank.ru": "banks", "nalog.gov.ru": "gov",
		"77.88.55.88/32": "ru", "77.88.0.0/10": "", "1.1.1.1/32": "", "example.com": "", "vk.com.example.org": "", "theins.ru": "", "www.theins.ru": "",
	} {
		if got := ReadyList(site, []string{"banks", "gov", "ru"}); got != want {
			t.Errorf("%s is in %q", site, got)
		}
		address := strings.TrimSuffix(site, "/32")
		if bare := wayOf(t, `{"lists": ["banks", "gov", "ru"]}`); !strings.Contains(address, "/") && (bare(address) == "DIRECT") != (want != "") {
			t.Errorf("the core disagrees about %s", site)
		}
	}
	if got := ReadyList("vk.com", []string{"banks", "gov"}); got != "" {
		t.Error("a list that is off:", got)
	}
	way = wayOf(t, `{"lists": ["banks", "gov"]}`)
	if got := way("vk.com") + way("sberbank.ru") + way("theins.ru") + way("87.240.129.133"); got != "VPNDIRECTVPNVPN" {
		t.Error("the choice of before:", got)
	}
	way = wayOf(t, `{"lists": ["ru"], "onlySites": true, "sites": ["vk.com"], "inside": ["example.com"]}`)
	if got := way("vk.com") + way("theins.ru") + way("example.com"); got != "VPNDIRECTDIRECT" {
		t.Error("only the chosen sites:", got)
	}
}

func TestRussianApps(t *testing.T) {
	for id, want := range map[string]bool{
		"ru.sberbankmobile": true, "ru.rostel": true, "ru.oneme.app": true, "com.vkontakte.android": true, "com.wildberries.ru": true,
		"ru.yandex.taxi": true, "com.yandex.bank": true, "ru.mail.mailapp": true, "www.metro.com": true,
		"ru.kinopoisk": true, "ru.kinopoisk.tv": true, "ru.start.androidtv": true, "com.vgtrk.smotrim.tv": true, "ru.rt.video.app.tv": true, "com.vk.tv": true,
		"com.google.android.youtube.tv": false, "com.yandex.browser": false, "com.yandex.browser.lite": false, "ru.yandex.searchplugin": false, "com.yandex.searchapp": false, "ru.mail.browser": false,
		"org.telegram.messenger": false, "com.android.chrome": false, "ru.sberbankmobile.fake": false, "ru.yandex": false, "#": false, "": false,
	} {
		if got := IsRussianApp(id); got != want {
			t.Error(id, got)
		}
	}
}
