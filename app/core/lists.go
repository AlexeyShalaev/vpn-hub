package core

import (
	_ "embed"
	"strings"
)

// Lists are the ready-made site lists that a person can switch on, by the id used in Settings.
var (
	//go:embed lists/banks.txt
	banks string
	//go:embed lists/gov.txt
	gov string
	//go:embed lists/ru.txt
	ru string
	//go:embed lists/ads.txt
	ads string

	siteLists = map[string][]string{"banks": strings.Fields(banks), "gov": strings.Fields(gov), "ru": strings.Fields(ru)}
)
