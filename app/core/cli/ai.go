package cli

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
)

// The program brings the instructions itself, so they always fit the version that is installed.
var (
	//go:embed ai_ru.md
	aiRu string
	//go:embed ai_en.md
	aiEn string
)

func (c *cli) guide() string {
	var text strings.Builder
	text.WriteString(strings.ReplaceAll(c.tr(aiRu, aiEn), "\r\n", "\n"))
	text.WriteString(c.tr("## Все команды\n\n", "## All commands\n\n"))
	for _, one := range commands() {
		fmt.Fprintf(&text, "- `vpnhub %s%s`: %s\n", one.name, c.arguments(one), c.tr(one.about[0], one.about[1]))
	}
	return text.String()
}

func (c *cli) ai(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	if system == "windows" && !c.Terminal { // PowerShell reads what comes from a program in the old alphabet of the system
		c.Language = "en"
	}
	if c.json {
		return c.print(map[string]string{"guide": c.guide(), "version": c.version})
	}
	_, err := io.WriteString(c.Out, c.guide())
	return err
}
