package cli

import (
	"os/exec"
	"strings"
)

func systemLanguage() string {
	text, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
	return strings.TrimSpace(string(text))
}
