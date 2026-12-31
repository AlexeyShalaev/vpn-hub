package cli

import (
	"cmp"
	"os"
	"strings"

	"golang.org/x/term"
)

// Terminal is the usual IO: the one of this process.
func Terminal() IO {
	reads, writes := isTerminal(os.Stdin), isTerminal(os.Stdout)
	return IO{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Env: os.Getenv, Environ: os.Environ,
		Reads: reads && isTerminal(os.Stderr), Terminal: writes, Language: languageOf(os.Getenv),
		Secret: func() (string, error) { text, err := term.ReadPassword(int(os.Stdin.Fd())); return string(text), err },
		Color:  writes && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && colors(os.Stdout),
	}
}

func isTerminal(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }

// languageOf follows the variables that all programs of a terminal follow, and then the system.
func languageOf(env func(string) string) string {
	name := cmp.Or(env("LC_ALL"), env("LC_MESSAGES"), env("LANG"))
	if name == "" {
		name = systemLanguage()
	}
	if strings.HasPrefix(strings.ToLower(name), "ru") {
		return "ru"
	}
	return "en"
}
