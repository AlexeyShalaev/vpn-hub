package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// Programs with AI that cannot run commands take the MCP server of mcp.go. Each of them keeps its servers in a file where a
// person may write too. An assistant that runs commands needs none of this: "vpnhub ai" is enough.

func assistantsCommand() command {
	return command{
		name: "assistants", args: "[connect|disconnect <program>]", flags: []string{"--read-only"}, about: [2]string{"подключить VPN Hub к программе с ИИ", "connect VPN Hub to a program with AI"},
		more: [2]string{
			"Показывает программы с ИИ, которым нужен сервер MCP: Claude Desktop, LM Studio, Cursor и Jan. connect дописывает его в настройки программы, прежний файл остаётся рядом с окончанием .before-vpnhub. С --read-only помощник может только смотреть. Помощнику, который сам выполняет команды, это не нужно: vpnhub ai.",
			"It shows the programs with AI that need an MCP server: Claude Desktop, LM Studio, Cursor and Jan. connect writes it into the settings of the program, the former file stays next to it with .before-vpnhub at the end. With --read-only the assistant can only look. An assistant that runs commands itself does not need this: vpnhub ai."},
		examples: []string{"vpnhub assistants", "vpnhub assistants connect lmstudio", "vpnhub assistants disconnect lmstudio"}, run: (*cli).assistants,
	}
}

type assistant struct {
	id, name string
	folders  func(home string, env func(string) string) []string // it is here when one of them is
	file     string
	extra    string // what its entry needs besides the command
	restart  bool
}

var allAssistants = []assistant{
	{id: "claude", name: "Claude Desktop", file: "claude_desktop_config.json", restart: true, folders: func(home string, env func(string) string) []string {
		if system == "windows" { // the one from the store has files of its own
			store, _ := filepath.Glob(filepath.Join(env("LOCALAPPDATA"), "Packages", "Claude_*", "LocalCache", "Roaming", "Claude"))
			return append(store, filepath.Join(env("APPDATA"), "Claude"))
		}
		return []string{appData(home, env, "Claude", ".config")}
	}},
	{id: "lmstudio", name: "LM Studio", file: "mcp.json", folders: func(home string, _ func(string) string) []string { return []string{filepath.Join(home, ".lmstudio")} }},
	{id: "cursor", name: "Cursor", file: "mcp.json", extra: `"type": "stdio"`, restart: true, folders: func(home string, _ func(string) string) []string { return []string{filepath.Join(home, ".cursor")} }},
	{id: "jan", name: "Jan", file: "mcp_config.json", extra: `"env": {}, "active": true`, restart: true, folders: func(home string, env func(string) string) []string {
		return []string{filepath.Join(appData(home, env, "Jan", ".local/share"), "data")}
	}},
}

func appData(home string, env func(string) string, name, linux string) string {
	switch system {
	case "windows":
		return filepath.Join(env("APPDATA"), name)
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", name)
	}
	return filepath.Join(home, linux, name)
}

// Home is the folder of the person. Tests replace it.
var Home = os.UserHomeDir

// files are the ones that the program reads, none when it is not on this computer.
func (one assistant) files(c *cli) (files []string) {
	home, err := Home()
	if err != nil {
		return nil
	}
	for _, folder := range one.folders(home, c.Env) {
		if about, err := os.Stat(folder); err == nil && about.IsDir() && filepath.IsAbs(folder) {
			files = append(files, filepath.Join(folder, one.file))
		}
	}
	return files
}

const (
	serversKey = "mcpServers"
	ourServer  = "vpnhub"
)

var errNotPlainJSON = errors.New("not plain JSON")

// field is one line of a JSON object. The order stays as the person has written it.
type field struct {
	key   string
	value json.RawMessage
}

func fieldsOf(text []byte) (fields []field, err error) {
	reader := json.NewDecoder(bytes.NewReader(text))
	if open, err := reader.Token(); err != nil || open != json.Delim('{') {
		return nil, errNotPlainJSON
	}
	for reader.More() {
		key, err := reader.Token()
		one := field{}
		if err == nil {
			one.key, _ = key.(string)
			err = reader.Decode(&one.value)
		}
		if err != nil {
			return nil, errNotPlainJSON
		}
		fields = append(fields, one)
	}
	if _, err := reader.Token(); err != nil || reader.More() {
		return nil, errNotPlainJSON
	}
	return fields, nil
}

func textOf(fields []field) json.RawMessage {
	out := []byte("{")
	for i, one := range fields {
		if i > 0 {
			out = append(out, ',')
		}
		key, _ := json.Marshal(one.key)
		out = append(append(append(out, key...), ':'), one.value...)
	}
	return append(out, '}')
}

func put(fields []field, key string, value json.RawMessage) []field {
	i := slices.IndexFunc(fields, func(one field) bool { return one.key == key })
	switch {
	case i < 0 && value == nil:
		return fields
	case i < 0:
		return append(fields, field{key, value})
	case value == nil:
		return slices.Delete(fields, i, i+1)
	}
	fields[i].value = value
	return fields
}

func get(fields []field, key string) json.RawMessage {
	for _, one := range fields {
		if one.key == key {
			return one.value
		}
	}
	return nil
}

// readServers gives the whole file and the servers in it. A file that is not there is empty.
func readServers(file string) (all, servers []field, text []byte, err error) {
	text, err = os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if text = bytes.TrimPrefix(text, []byte("\ufeff")); len(bytes.TrimSpace(text)) == 0 {
		return nil, nil, text, nil
	}
	if all, err = fieldsOf(text); err != nil {
		return nil, nil, nil, err
	}
	if own := get(all, serversKey); own != nil && string(own) != "null" {
		servers, err = fieldsOf(own)
	}
	return all, servers, text, err
}

// writeServer puts the entry into the file, or takes it out when it is nil.
func writeServer(file string, entry json.RawMessage) error {
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real // some people keep such files in another place
	}
	all, servers, before, err := readServers(file)
	if err != nil {
		return err
	}
	if entry == nil && get(servers, ourServer) == nil {
		return nil
	}
	var next bytes.Buffer
	if err := json.Indent(&next, textOf(put(all, serversKey, textOf(put(servers, ourServer, entry)))), "", "  "); err != nil {
		return err
	}
	next.WriteByte('\n')
	mode := os.FileMode(0o600) // other servers may have keys there
	if about, err := os.Stat(file); err == nil {
		mode = about.Mode().Perm()
	}
	if before != nil {
		if err := os.WriteFile(file+".before-vpnhub", before, mode); err != nil {
			return err
		}
	}
	if err := os.WriteFile(file+".vpnhub-new", next.Bytes(), mode); err != nil {
		return err
	}
	if err := os.Rename(file+".vpnhub-new", file); err != nil {
		_ = os.Remove(file + ".vpnhub-new")
		return err
	}
	return nil
}

func (one assistant) entry(command string, readOnly bool) json.RawMessage {
	args := []string{"mcp"}
	if readOnly {
		args = append(args, "--read-only")
	}
	path, _ := json.Marshal(command)
	list, _ := json.Marshal(args)
	text := `{"command": ` + string(path) + `, "args": ` + string(list)
	if one.extra != "" {
		text += ", " + one.extra
	}
	return json.RawMessage(text + "}")
}

type assistantJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Connected bool     `json:"connected"`
	ReadOnly  bool     `json:"readOnly"`
	Restart   bool     `json:"needsRestart"`
	Files     []string `json:"files"`
}

func (c *cli) lookAt(one assistant) assistantJSON {
	out := assistantJSON{ID: one.id, Name: one.name, Restart: one.restart, Files: one.files(c)}
	for _, file := range out.Files {
		_, servers, _, _ := readServers(file)
		var entry struct{ Args []string }
		if text := get(servers, ourServer); text != nil && json.Unmarshal(text, &entry) == nil {
			out.Connected, out.ReadOnly = true, slices.Contains(entry.Args, "--read-only")
		}
	}
	return out
}

func (c *cli) assistants(args []string) error {
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "connect" && args[0] != "disconnect" {
			return c.misused(c.tr("например: vpnhub assistants connect lmstudio", "for example: vpnhub assistants connect lmstudio"))
		}
		low := strings.ToLower(args[1])
		i := slices.IndexFunc(allAssistants, func(one assistant) bool { return one.id == low || strings.ToLower(one.name) == low })
		if i < 0 {
			return &problem{misused, "no_such_program", c.tr("нет такой программы: ", "no such program: ") + args[1] + ". " + c.tr("Есть: ", "There are: ") + "claude, lmstudio, cursor, jan"}
		}
		one := allAssistants[i]
		files, entry := one.files(c), json.RawMessage(nil)
		if len(files) == 0 {
			return c.failed("not_installed", one.name+": на этом компьютере не найден", one.name+": not found on this computer")
		}
		if args[0] == "connect" {
			command, err := client.CommandPath()
			if err != nil {
				return err
			}
			entry = one.entry(command, c.has("--read-only"))
		}
		for _, file := range files {
			err := writeServer(file, entry)
			if errors.Is(err, errNotPlainJSON) {
				text := ""
				if entry != nil {
					text = c.tr(". Впишите в mcpServers сами: ", ". Write this into mcpServers yourself: ") + `"` + ourServer + `": ` + string(entry)
				}
				return c.failed("not_changed", "в файле есть комментарии или ошибка, поэтому он не тронут: "+file+text, "the file has comments or a mistake, so it was not touched: "+file+text)
			}
			if err != nil {
				return &problem{failed, "not_changed", c.tr("файл не изменён: ", "the file was not changed: ") + err.Error()}
			}
		}
		if c.json {
			return c.print(c.lookAt(one))
		}
		done := c.tr(": подключено", ": connected")
		if entry == nil {
			done = c.tr(": отключено", ": disconnected")
		}
		if one.restart {
			done += c.tr(". Закройте программу совсем и откройте снова", ". Close the program completely and open it again")
		}
		c.say(one.name + done)
		return nil
	}
	found, rows := []assistantJSON{}, [][]string{}
	for _, one := range allAssistants {
		about := c.lookAt(one)
		if len(about.Files) == 0 {
			continue
		}
		state := c.tr("не подключено", "not connected")
		switch {
		case about.ReadOnly:
			state = c.tr("подключено, только смотреть", "connected, can only look")
		case about.Connected:
			state = c.tr("подключено", "connected")
		}
		found, rows = append(found, about), append(rows, []string{one.name, one.id, state})
	}
	if c.json {
		command, err := client.CommandPath()
		if err != nil {
			return err
		}
		return c.print(map[string]any{"programs": found, "command": command})
	}
	if len(rows) > 0 {
		c.table([]string{c.tr("Программа", "Program"), c.tr("В командах", "In commands"), ""}, rows)
	} else {
		c.note(c.tr("Claude Desktop, LM Studio, Cursor и Jan здесь не найдены. Другой программе с MCP впишите команду vpnhub с аргументом mcp", "Claude Desktop, LM Studio, Cursor and Jan are not found here. Give another program with MCP the command vpnhub with the argument mcp"))
	}
	c.note(c.tr("Помощнику, который сам выполняет команды, скажите: «Выполни vpnhub ai и помоги мне с VPN»", "Tell an assistant that runs commands itself: “Run vpnhub ai and help me with the VPN”"))
	return nil
}
