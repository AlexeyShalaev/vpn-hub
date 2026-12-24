package cli

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"

	"golang.org/x/sys/windows"
)

// replace runs the command and ends with its exit code.
func (c *cli) replace(path string, args, env []string) error {
	signal.Notify(make(chan os.Signal, 1), os.Interrupt) // Ctrl+C is for the command
	command := exec.Command(path, args[1:]...)
	command.Env, command.Stdin, command.Stdout, command.Stderr = env, c.In, c.Out, c.Err
	err := command.Run()
	if ended := new(exec.ExitError); errors.As(err, &ended) {
		c.exit = ended.ExitCode()
		return nil
	}
	return err
}

func systemLanguage() string {
	names, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(names) == 0 {
		return ""
	}
	return names[0]
}

// colors asks an older console to understand them.
func colors(file *os.File) bool {
	var mode uint32
	console := windows.Handle(file.Fd())
	return windows.GetConsoleMode(console, &mode) == nil &&
		windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
