package cli

import (
	_ "embed"
	"encoding/json"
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
	if system == "windows" && !c.Terminal && !c.json { // PowerShell reads what comes from a program in the old alphabet of the system
		c.Language = "en"
	}
	guide := c.guide()
	if c.has("--chat") {
		seen, err := c.everything()
		if err != nil {
			return err
		}
		text, err := json.Marshal(seen)
		if err != nil {
			return err
		}
		guide = c.tr(chatRu, chatEn) + "\n" + guide + c.tr("\n## Снимок этого компьютера\n\n", "\n## The snapshot of this computer\n\n") + "```json\n" + string(text) + "\n```\n"
	}
	if c.json {
		return c.print(map[string]string{"guide": guide, "version": c.version})
	}
	_, err := io.WriteString(c.Out, guide)
	return err
}

// What stands first for a chat that cannot run anything.
const (
	chatRu = `Помоги мне настроить VPN. Ниже инструкция и снимок моего компьютера. Команды выполнять ты здесь не можешь: всё, что нужно знать, есть в снимке.
Сначала скажи простыми словами, что видишь и что советуешь. Если надо что-то изменить, закончи ответ одним блоком кода: по одной команде на строке, без слова vpnhub, только из тех, что могут быть в плане. Я вставлю твой ответ в приложение, и оно покажет, что изменится.
`
	chatEn = `Help me set up my VPN. Below are the instructions and a snapshot of my computer. You cannot run commands here: all that you need to know is in the snapshot.
First tell me in simple words what you see and what you advise. When something should change, end the answer with one block of code: one command on each line, without the word vpnhub, only those that a plan may have. I paste your answer into the app, and it shows what changes.
`
)
