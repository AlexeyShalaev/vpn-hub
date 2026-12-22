//go:build !windows

package desktop

import "encoding/json"

func asPerson(string, json.RawMessage) (any, bool, error) { return nil, false, nil }
