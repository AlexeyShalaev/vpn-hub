package cli

import (
	"maps"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// The scripts ask the command itself what may come next: "vpnhub __complete <the words so far>", the last of them is
// the one that is being typed. It gives a line for each answer.
var completions = map[string]string{
	"zsh": `#compdef vpnhub
_vpnhub() {
  local -a found
  found=("${(@f)$(vpnhub __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
  if [[ -n $found ]]; then compadd -- $found; elif [[ $words[2] == (run|import) ]]; then _files; fi
}
# a file of completions is read when it is needed first
if [[ $funcstack[1] == _vpnhub ]]; then _vpnhub; else compdef _vpnhub vpnhub; fi
`,
	"bash": `_vpnhub() {
  local line
  COMPREPLY=()
  while IFS= read -r line; do
    [ -n "$line" ] && COMPREPLY+=("$(printf '%q' "$line")")
  done < <(vpnhub __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
}
complete -o default -F _vpnhub vpnhub
`,
	"fish": `complete -c vpnhub -f -a '(vpnhub __complete (commandline -opc)[2..-1] (commandline -ct | string unescape) 2>/dev/null)'
`,
	"powershell": `Register-ArgumentCompleter -Native -CommandName vpnhub -ScriptBlock {
  param($word, $line, $cursor)
  $words = @($line.CommandElements | Select-Object -Skip 1 | ForEach-Object { "$($_.Extent.Text)".Trim("'", '"') })
  if (-not $word) { $words += '__empty' }
  $before = [Console]::OutputEncoding
  [Console]::OutputEncoding = [Text.Encoding]::UTF8
  try { $found = @(vpnhub __complete @words 2>$null) } finally { [Console]::OutputEncoding = $before }
  $found | Where-Object { $_ } | ForEach-Object {
    $text = if ($_ -match '^[\w.-]+$') { $_ } else { "'" + $_.Replace("'", "''") + "'" }
    [Management.Automation.CompletionResult]::new($text, $_, 'ParameterValue', $_)
  }
}
`,
}

func (c *cli) completion(args []string) error {
	if len(args) != 1 || completions[strings.ToLower(args[0])] == "" {
		return c.misused(c.tr("для какой оболочки? ", "for which shell? ") + "vpnhub completion zsh|bash|fish|powershell")
	}
	script := completions[strings.ToLower(args[0])]
	if c.json {
		return c.print(map[string]string{"script": script})
	}
	_, err := c.Out.Write([]byte(script))
	return err
}

var nextWords = map[string][]string{
	"programs": {"all", "add", "remove"}, "others": {"off", "leave", "ask"}, "hubs": {"use", "rename", "address", "remove", "refresh"}, "notice": {"done"},
	"shared": {"on", "off", "sync", "hub", "alone", "together", "lists"}, "backup": {"save", "load", "reset"}, "move": {"give", "take"}, "proxy": {"on", "off", "new-password"},
	"guests": {"on", "off", "password", "new-password", "here", "let", "forget"},
	"home":   {"start", "stop", "run", "update", "open", "add", "key", "api", "take", "back", "move", "cancel", "remove"},
	"copies": {"on", "off", "now"},
	"subs":   {"update", "servers", "rename", "remove"},
	"advice": {"yes", "later", "never"}, "ask": {"done"}, "assistants": {"connect", "disconnect"},
}

// complete is silent when something is wrong: the person is only typing.
func (c *cli) complete(args []string) {
	if len(args) == 0 {
		args = []string{""}
	}
	typed := args[len(args)-1]
	if typed == "__empty" { // PowerShell 5 loses an empty word
		typed = ""
	}
	found := []string{}
	switch before := args[:len(args)-1]; {
	case strings.HasPrefix(typed, "-"):
		if len(before) > 0 {
			i := slices.IndexFunc(commands(), func(one command) bool { return one.name == before[0] })
			if i >= 0 {
				found = commands()[i].flags
			}
		}
		found = append([]string{"--json", "--help"}, found...)
	case len(before) == 0:
		for _, one := range commands() {
			found = append(found, one.name)
		}
	case len(before) == 1 && before[0] == "city":
		found = c.citiesFor(typed)
	case before[0] == "protocols":
		found = c.protocolsFor(before[1:], typed)
	case len(before) == 1 && before[0] == "settings":
		for _, one := range settings() {
			found = append(found, one.name)
		}
	case len(before) == 2 && before[0] == "settings":
		if i := slices.IndexFunc(settings(), func(one setting) bool { return one.name == before[1] }); i >= 0 {
			if found = settings()[i].may; !slices.Contains(found, usual) {
				found = append(slices.Clone(found), usual)
			}
		}
	case before[len(before)-1] == "--to" && before[0] != "hubs", len(before) == 1 && before[0] == "through":
		if found = c.citiesFor(typed); before[0] == "through" {
			found = append(found, no)
		}
	case before[0] == "auto" && len(before) == 1:
		found = []string{"order", "on", "off", "reset"}
	case before[0] == "auto" && before[1] != "reset":
		found = slices.DeleteFunc(c.citiesFor(typed), isAuto)
	case before[0] == "ways" && len(before) == 1:
		found = []string{"add", "remove"}
	case before[0] == "ways":
		found = readySets
	case len(before) == 1 && (before[0] == "need" || before[0] == "compare"):
		if a, err := c.load(); err == nil {
			found = slices.Sorted(maps.Keys(a.Services))
		}
	case before[0] == "need" && len(before) == 2:
		found = append(slices.Clone(needWays), usual, "check")
	case before[0] == "traffic" && len(before) == 1:
		found = []string{"forget"}
	case len(before) == 2 && before[0] == "assistants":
		for _, one := range allAssistants {
			found = append(found, one.id)
		}
	case len(before) == 1 && before[0] == "hosters":
		for code := range setup.Countries {
			found = append(found, strings.ToLower(code))
		}
		slices.Sort(found)
	case len(before) == 1 && nextWords[before[0]] != nil:
		found = nextWords[before[0]]
	case len(before) > 1 && before[0] == "hubs", len(before) == 2 && (before[0] == "copies" || before[0] == "home" && before[1] == "take"), len(before) == 2 && before[0] == "shared" && before[1] == "hub":
		if a, err := c.load(); err == nil {
			for _, h := range a.Hubs {
				found = append(found, h.Name)
			}
		}
	case len(before) == 1 && (before[0] == "allow" || before[0] == "only"):
		found = []string{"add", "remove"}
	case len(before) > 1 && (before[0] == "allow" || before[0] == "only") && before[1] == "remove":
		if state, err := c.state(); err == nil {
			for _, site := range texts(state[map[string]string{"allow": "allowed", "only": "vpnSites"}[before[0]]]) {
				found = append(found, shown(site))
			}
		}
	case len(before) == 1 && before[0] == "pause":
		found = []string{"15m", "1h"}
	case len(before) == 1 && before[0] == "direct":
		found = []string{"add", "remove"}
	case len(before) > 1 && before[0] == "direct":
		if a, err := c.load(); err == nil {
			list := a.Sites
			if before[1] == "add" { // those that may go direct again
				list = a.Inside
			}
			for _, site := range list {
				found = append(found, shown(site))
			}
		}
	case len(before) == 1 && before[0] == "own":
		found = []string{"on", "off", "remove", "rename", "names"}
	case len(before) == 2 && before[0] == "own":
		if a, err := c.load(); err == nil {
			for _, o := range a.Own {
				found = append(found, o.Name)
			}
		}
	case len(before) == 2 && before[0] == "subs":
		if a, err := c.load(); err == nil {
			for _, s := range a.Subs {
				found = append(found, s.Name)
			}
		}
	case len(before) == 1 && before[0] == "completion":
		found = []string{"zsh", "bash", "fish", "powershell"}
	case len(before) == 1 && before[0] == "help":
		c.complete([]string{typed})
	}
	for _, one := range found {
		if strings.HasPrefix(strings.ToLower(one), strings.ToLower(typed)) {
			c.say(one)
		}
	}
}

// citiesFor gives the names in the letters that the person types: shells keep only what begins like that.
func (c *cli) citiesFor(typed string) []string {
	a, err := c.load()
	if err != nil {
		return nil
	}
	found := []string{"auto"}
	for _, h := range a.places() {
		for _, s := range h.servers {
			if !s.ready() {
				continue
			}
			for _, one := range append([]string{s.Name}, spellings(s.Name)...) {
				if one != "" && !slices.Contains(found, one) && strings.HasPrefix(one, typed) {
					found = append(found, one)
					break
				}
			}
		}
	}
	return found
}
