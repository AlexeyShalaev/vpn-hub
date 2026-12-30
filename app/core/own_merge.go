package core

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/move"
)

// Move hands connections and settings over between two devices of a person, see move.Do.
func Move(ask string) (string, error) { return move.Do(ask) }

// ownSub is a subscription as the interface keeps it. The core needs only these two.
type ownSub struct{ ID, URL string }

// MergeOwn puts the connections from another device of the person to those of this one. It gets {"own", "subs": what is
// here, "from": {"own", "subs"}} and gives {"own", "subs": all of them now, "added", "renewed", "off": names}. Nothing goes
// away and nothing comes twice: what is here already only gets the keys of the other device. A new one that wants the same
// networks as another is off.
func MergeOwn(text string) string {
	type side struct {
		Own  []Own
		Subs []map[string]any
	}
	var ask struct {
		side
		From side
	}
	_ = json.Unmarshal([]byte(text), &ask)
	out := struct {
		Own     []Own            `json:"own"`
		Subs    []map[string]any `json:"subs"`
		Added   []string         `json:"added"`
		Renewed []string         `json:"renewed"`
		Off     []string         `json:"off"`
	}{append([]Own{}, ask.Own...), append([]map[string]any{}, ask.Subs...), []string{}, []string{}, []string{}}

	lists := map[string]string{} // the id there and the id here
	for _, sub := range ask.From.Subs {
		theirs := subOf(sub)
		if theirs.ID == "" || linkOf(theirs.URL) == "" {
			continue
		}
		i := slices.IndexFunc(out.Subs, func(one map[string]any) bool { return subOf(one).URL == theirs.URL })
		if i >= 0 {
			lists[theirs.ID] = subOf(out.Subs[i]).ID
			continue
		}
		for n := 2; slices.ContainsFunc(out.Subs, func(one map[string]any) bool { return subOf(one).ID == sub["id"] }); n++ {
			sub["id"] = theirs.ID + strconv.Itoa(n)
		}
		lists[theirs.ID] = subOf(sub).ID
		delete(sub, "gone") // it has the ids of the other device
		out.Subs = append(out.Subs, sub)
	}

	for _, theirs := range ask.From.Own {
		_, good := theirs.connection()
		if !good || !ownID.MatchString(theirs.ID) {
			continue
		}
		if theirs.From = lists[theirs.From]; theirs.From == "" {
			theirs.Item = ""
		}
		same := func(mine Own) bool {
			return mine.ID == theirs.ID || theirs.From != "" && mine.From == theirs.From && mine.Item == theirs.Item || reflect.DeepEqual(mine.Core, theirs.Core)
		}
		if i := slices.IndexFunc(out.Own, same); i >= 0 {
			mine := &out.Own[i]
			if !reflect.DeepEqual([]any{mine.Core, masked(mine.Networks), mine.DNS}, []any{theirs.Core, masked(theirs.Networks), theirs.DNS}) {
				mine.Core, mine.Networks, mine.DNS = theirs.Core, theirs.Networks, theirs.DNS
				out.Renewed = append(out.Renewed, mine.Name)
			}
			continue
		}
		name := theirs.Name
		for n := 2; slices.ContainsFunc(out.Own, func(one Own) bool { return strings.EqualFold(one.Name, theirs.Name) }); n++ {
			theirs.Name = name + " " + strconv.Itoa(n)
		}
		if theirs.On && slices.ContainsFunc(out.Own, func(one Own) bool { return one.On && len(theirs.Clash(one)) > 0 }) {
			theirs.On = false
			out.Off = append(out.Off, theirs.Name)
		}
		out.Own, out.Added = append(out.Own, theirs), append(out.Added, theirs.Name)
	}
	return asJSON(out)
}

func subOf(sub map[string]any) (out ownSub) {
	out.ID, _ = sub["id"].(string)
	out.URL, _ = sub["url"].(string)
	return out
}
