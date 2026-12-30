package core

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const mergeKey = "YAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="

func wireguardAt(host string) map[string]any {
	return map[string]any{"type": "wireguard", "server": host, "port": 51820, "ip": "10.8.0.2", "private-key": mergeKey, "public-key": mergeKey}
}

func trojanAt(host, password string) map[string]any {
	return map[string]any{"type": "trojan", "server": host, "port": 443, "password": password, "sni": host}
}

func merged(t *testing.T, here, there map[string]any) (out struct {
	Own                 []Own
	Subs                []map[string]any
	Added, Renewed, Off []string
}) {
	t.Helper()
	ask := map[string]any{"from": there}
	for key, value := range here {
		ask[key] = value
	}
	if err := json.Unmarshal([]byte(MergeOwn(asJSON(ask))), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func namesOf(list []Own) (names []string) {
	for _, one := range list {
		names = append(names, one.Name)
	}
	return names
}

func TestConnectionsFromAnotherDevice(t *testing.T) {
	all := []string{everything}
	here := map[string]any{
		"own": []Own{
			{ID: "own-home1", Name: "Home", On: true, Networks: []string{"10.8.0.0/24"}, Names: []string{"nas.lan"}, Core: wireguardAt("home.example.com")},
			{ID: "own-riga1", Name: "Riga", On: true, Networks: all, Core: trojanAt("riga.example.com", "old"), From: "sub-here", Item: "Riga 1"},
			{ID: "own-same1", Name: "My key", Networks: all, Core: trojanAt("one.example.com", "p")},
		},
		"subs": []any{map[string]any{"id": "sub-here", "name": "Seller", "url": "https://seller.example.com/a", "used": 5}},
	}
	there := map[string]any{
		"own": []Own{
			{ID: "own-riga2", Name: "Riga", On: true, Networks: all, Core: trojanAt("riga.example.com", "new"), From: "sub-there", Item: "Riga 1"},
			{ID: "own-oslo2", Name: "Oslo", On: true, Networks: all, Core: trojanAt("oslo.example.com", "p"), From: "sub-there", Item: "Oslo"},
			{ID: "own-home2", Name: "home", On: true, Networks: []string{"10.8.0.0/16"}, Core: wireguardAt("office.example.com")},
			{ID: "own-same2", Name: "The same key", On: true, Networks: all, Core: trojanAt("one.example.com", "p")},
			{ID: "own-other", Name: "Another", On: true, Networks: all, Core: trojanAt("two.example.com", "p"), From: "sub-lost", Item: "x"},
			{ID: "own-bad01", Name: "No key", On: true, Networks: all, Core: map[string]any{"type": "wireguard", "server": "x.example.com", "port": 1}},
			{ID: "../../etc", Name: "A wrong id", On: true, Networks: all, Core: trojanAt("three.example.com", "p")},
		},
		"subs": []any{
			map[string]any{"id": "sub-there", "name": "The seller", "url": "https://seller.example.com/a"},
			map[string]any{"id": "sub-here", "name": "Another", "url": "https://another.example.com/b", "gone": []string{"own-x"}},
			map[string]any{"id": "sub-file", "name": "A file", "url": "file:///etc/passwd"},
		},
	}
	got := merged(t, here, there)
	if want := []string{"Home", "Riga", "My key", "Oslo", "home 2", "Another"}; !slices.Equal(namesOf(got.Own), want) {
		t.Fatalf("%q", namesOf(got.Own))
	}
	if !slices.Equal(got.Added, []string{"Oslo", "home 2", "Another"}) || !slices.Equal(got.Renewed, []string{"Riga"}) || !slices.Equal(got.Off, []string{"home 2"}) {
		t.Fatalf("added %q, renewed %q, off %q", got.Added, got.Renewed, got.Off)
	}
	riga, oslo, home, another := got.Own[1], got.Own[3], got.Own[4], got.Own[5]
	if riga.ID != "own-riga1" || riga.Core["password"] != "new" || oslo.From != "sub-here" || home.On || another.From != "" || another.Item != "" {
		t.Fatalf("%+v", got.Own)
	}
	if !reflect.DeepEqual(got.Own[0].Names, []string{"nas.lan"}) {
		t.Fatal("what is here has changed:", got.Own[0])
	}
	if len(got.Subs) != 2 || got.Subs[0]["used"] != 5. || got.Subs[1]["id"] != "sub-here2" || got.Subs[1]["gone"] != nil {
		t.Fatal(got.Subs)
	}

	// once more: nothing new
	again := merged(t, map[string]any{"own": got.Own, "subs": got.Subs}, there)
	if len(again.Added)+len(again.Renewed)+len(again.Off) != 0 || !reflect.DeepEqual(again.Own, got.Own) || len(again.Subs) != 2 {
		t.Fatalf("%+v", again)
	}
}

func TestNothingFromAnotherDevice(t *testing.T) {
	for _, text := range []string{"", "{}", `{"from": {"own": 1}}`} {
		if got := MergeOwn(text); !strings.HasPrefix(got, `{"own":[],"subs":[],"added":[]`) {
			t.Error(text, got)
		}
	}
}
