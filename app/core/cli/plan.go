package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// A plan is a list of ordinary commands that take effect together: the VPN connects again once, and when the internet does
// not come back, everything is as before. It was made for assistants, so a person sees what changes before it does.

func planCommands() []command {
	return []command{
		{
			name: "plan", args: "<command>...", about: [2]string{"показать, что изменят команды, и ничего не менять", "show what some commands would change, and change nothing"},
			more: [2]string{
				"Каждая команда пишется в кавычках и без слова vpnhub. Вместо них можно поставить -, тогда команды берутся со стандартного ввода, по одной на строке. Если счёт трафика включён, видно, что из прошлых 30 дней пошло бы другим путём.\nВ план входят: " + strings.Join(planned, ", ") + ".",
				"Each command stands in quotes and without the word vpnhub. Write - instead of them to read the commands from the standard input, one on each line. With the counting of traffic on, it shows what of the last 30 days would go another way.\nA plan may have: " + strings.Join(planned, ", ") + "."},
			examples: []string{`vpnhub plan "need youtube auto" "direct add example.com"`}, run: (*cli).plan,
		},
		{
			name: "apply", args: "<command>...", flags: []string{"--yes", "--timeout"}, about: [2]string{"выполнить несколько команд разом", "carry out several commands at once"},
			more: [2]string{
				"Сначала показывает то же, что vpnhub plan, и спрашивает согласия, --yes отвечает заранее. VPN переподключается не больше одного раза. Если он работал, а после изменений не заработал за 45 секунд, всё само возвращается как было. Другой срок — в --timeout.",
				"First it shows the same as vpnhub plan and asks for a consent, --yes gives it beforehand. The VPN connects again once at most. When it worked before and does not within 45 seconds after the change, everything goes back by itself. --timeout sets another limit."},
			examples: []string{`vpnhub apply "need youtube auto" "direct add example.com"`, "vpnhub undo"}, run: (*cli).apply,
		},
		{
			name: "undo", about: [2]string{"вернуть, как было до последнего vpnhub apply", "go back to what was before the last vpnhub apply"},
			more:     [2]string{"То, что вы успели поменять после него, останется.", "What you have changed since then stays."},
			examples: []string{"vpnhub undo"}, run: (*cli).undo,
		},
	}
}

// planned are the commands that only change the choices of the person: nothing in a plan may happen before it is applied.
var planned = []string{"need", "direct", "only", "allow", "programs", "ways", "city", "auto", "through", "protocols", "settings"}

// draft takes the place of what the service keeps while a plan is made.
type draft struct {
	state string
	takes takes
}

var errNotPlanned = errors.New("not in a plan")

// ask answers instead of the service. What only reads goes to the real one.
func (d *draft) ask(method string, args, result any) (done bool, err error) {
	give := func(value any) (bool, error) {
		text, err := json.Marshal(value)
		if err == nil && result != nil {
			err = json.Unmarshal(text, result)
		}
		return true, err
	}
	switch method {
	case "read":
		if args == "state" {
			return give(d.state)
		}
		return false, nil
	case "save":
		d.state = args.(map[string]string)["state"]
		return give(true)
	case "guard":
		d.takes = max(d.takes, atOnce)
		return true, nil
	case "restart":
		d.takes = again
		return true, nil
	case "status", "site", "dns", "service", "openedPast", "led", "list":
		return false, nil
	}
	return true, errNotPlanned
}

type planStep struct {
	Command string `json:"command"`
	Changes bool   `json:"changes"` // false when it is like that already
}

type planMove struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Name  string     `json:"name"`
	Bytes int64      `json:"bytes"`
	From  reasonJSON `json:"from"`
	To    reasonJSON `json:"to"`
}

type changes struct {
	Steps      []planStep `json:"commands"`
	Reconnects bool       `json:"reconnects"`
	Days       int        `json:"days"`
	VPNBefore  int64      `json:"vpnBytesBefore"`
	VPNAfter   int64      `json:"vpnBytesAfter"`
	Moves      []planMove `json:"moves"`

	before, after string
	takes         takes
}

// wordsOf cuts a command like a shell does, as far as names of cities and programs need it.
func wordsOf(line string) (words []string, whole bool) {
	word, open, quote := "", false, rune(0)
	for _, sign := range line {
		switch {
		case quote != 0 && sign == quote:
			quote = 0
		case quote != 0:
			word += string(sign)
		case sign == '"' || sign == '\'':
			quote, open = sign, true
		case sign == ' ' || sign == '\t':
			if open {
				words = append(words, word)
			}
			word, open = "", false
		default:
			word, open = word+string(sign), true
		}
	}
	if open {
		words = append(words, word)
	}
	return words, quote == 0
}

// inBlocks takes the blocks of code out of the answer of a chat. A text without them is only commands.
func inBlocks(text string) string {
	parts := strings.Split(text, "```")
	if len(parts) < 3 {
		return text
	}
	out := ""
	for i := 1; i < len(parts); i += 2 {
		_, inside, _ := strings.Cut(parts[i], "\n") // the name of the language stands first
		out += inside + "\n"
	}
	return out
}

const mostSteps = 200

func (c *cli) steps(args []string) ([]string, error) {
	if len(args) == 1 && args[0] == "-" {
		text, err := io.ReadAll(io.LimitReader(c.In, longestBackup))
		if err != nil {
			return nil, err
		}
		args = strings.Split(inBlocks(string(text)), "\n")
	}
	steps := []string{}
	for _, line := range args {
		if line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		steps = append(steps, strings.TrimSpace(strings.TrimPrefix(line, "vpnhub ")))
	}
	if len(steps) == 0 || len(steps) > mostSteps {
		return nil, c.misused(c.tr(`какие команды? Например: vpnhub plan "need youtube auto" "direct add example.com"`, `which commands? For example: vpnhub plan "need youtube auto" "direct add example.com"`))
	}
	return steps, nil
}

// try carries the commands out on a draft.
func (c *cli) try(steps []string) (*changes, error) {
	text := ""
	if err := c.ask("read", "state", &text); err != nil {
		return nil, err
	}
	out := &changes{Steps: []planStep{}, Days: keptDays, Moves: []planMove{}, before: text}
	mine, script, given := c.IO, c.json, c.flags
	c.draft = &draft{state: text}
	defer func() { c.IO, c.json, c.flags, c.draft, c.exit = mine, script, given, nil, fine }()
	c.Out, c.Err, c.In, c.Reads, c.json = io.Discard, io.Discard, strings.NewReader(""), false, false
	for i, step := range steps {
		wrong := func(why string) error {
			return &problem{misused, "bad_plan", fmt.Sprintf(c.tr("команда %d, «%s»: %s", "command %d, “%s”: %s"), i+1, step, why)}
		}
		words, whole := wordsOf(step)
		if !whole || len(words) == 0 {
			return nil, wrong(c.tr("кавычка не закрыта", "a quote is not closed"))
		}
		if !slices.Contains(planned, words[0]) || slices.Contains(words, "--help") || slices.Contains(words, "-") {
			return nil, wrong(c.tr("в план входят только: ", "a plan may have only: ") + strings.Join(planned, ", "))
		}
		if slices.Contains(words, "count-traffic") {
			return nil, wrong(c.tr("счёт трафика меняют отдельно: выключение стирает числа", "the counting is changed apart: turning it off erases the numbers"))
		}
		was := c.draft.state
		c.flags = map[string]string{}
		if err := c.start(words); err != nil {
			if errors.Is(err, client.ErrNoService) {
				return nil, err
			}
			if errors.Is(err, errNotPlanned) {
				return nil, wrong(c.tr("это делают отдельной командой", "this takes a command of its own"))
			}
			return nil, wrong(err.Error())
		}
		out.Steps = append(out.Steps, planStep{step, !sameState(was, c.draft.state)})
	}
	out.after, out.takes = c.draft.state, c.draft.takes
	if sameState(out.before, out.after) {
		out.takes = byItself
	}
	out.Reconnects = out.takes == again && !onlyRules(out.before, out.after)
	return out, nil
}

// decoded keeps the numbers as they are written.
func decoded(state string) map[string]any {
	out := map[string]any{}
	reader := json.NewDecoder(strings.NewReader(state))
	reader.UseNumber()
	_ = reader.Decode(&out)
	return out
}

// onlyRules tells that a change only says what goes where: the running VPN takes that without a new connection, see
// core/rules.go.
func onlyRules(a, b string) bool {
	rest := func(state string) map[string]any {
		out := decoded(state)
		for _, key := range []string{"sites", "vpnSites", "inside", "onlySites", "lists", "lan", "apps", "vpnApps", "onlyApps",
			"services", "shared", "noAds", "fraud", "allowed"} {
			delete(out, key)
		}
		hubs, _ := out["hubs"].([]any)
		for _, one := range hubs {
			if one, ok := one.(map[string]any); ok {
				delete(one, "hubSites")
			}
		}
		return out
	}
	return reflect.DeepEqual(rest(a), rest(b))
}

func sameState(a, b string) bool { return a == b || reflect.DeepEqual(decoded(a), decoded(b)) }

// weigh tells what of the traffic that was counted would go another way.
func (c *cli) weigh(a *app, plan *changes) error {
	var used struct {
		Items []struct {
			ID, Kind, Name string
			VPN, Direct    int64
		}
	}
	if err := c.askJSON("used", plan.Days, &used); err != nil {
		return err
	}
	question := func(kind, id string) string {
		if kind == "program" {
			return "app:" + id
		}
		return id
	}
	what := []string{}
	for _, one := range used.Items {
		if plan.VPNBefore += one.VPN; one.ID != "" {
			what = append(what, question(one.Kind, one.ID))
		}
	}
	plan.VPNAfter = plan.VPNBefore
	if sameState(plan.before, plan.after) || len(what) == 0 {
		return nil
	}
	before, err := c.reasons(plan.before, what)
	if err != nil {
		return err
	}
	after, err := c.reasons(plan.after, what)
	if err != nil {
		return err
	}
	for _, one := range used.Items {
		from, known := before[question(one.Kind, one.ID)]
		to, still := after[question(one.Kind, one.ID)]
		if one.ID == "" || !known || !still || from.Way == to.Way {
			continue
		}
		bytes := one.VPN
		switch {
		case from.Way == "direct" && to.Way != "blocked":
			bytes = one.Direct
			plan.VPNAfter += bytes
		case from.Way == "direct":
			bytes = one.Direct
		case to.Way == "direct" || to.Way == "blocked":
			plan.VPNAfter -= bytes
		}
		if bytes > 0 {
			plan.Moves = append(plan.Moves, planMove{one.ID, one.Kind, plain(one.Name), bytes, a.reasonOf(from), a.reasonOf(to)})
		}
	}
	return nil
}

func (c *cli) tellPlan(a *app, plan *changes) {
	for _, step := range plan.Steps {
		if !step.Changes {
			step.Command += c.paint(grey, c.tr("  (уже так)", "  (it is like that already)"))
		}
		c.say("  " + step.Command)
	}
	if !a.Usage {
		c.note(c.tr("Счёт трафика выключен, поэтому не видно, сколько пойдёт другим путём. Включить: vpnhub settings count-traffic on",
			"The counting of traffic is off, so nobody knows how much would go another way. To turn it on: vpnhub settings count-traffic on"))
	} else if len(plan.Moves) > 0 {
		c.say(fmt.Sprintf(c.tr("За %d дней через VPN прошло %s, с этими правилами было бы %s:", "In %d days %s went through the VPN, with these rules it would be %s:"),
			plan.Days, c.bytes(plan.VPNBefore), c.bytes(plan.VPNAfter)))
		for _, one := range plan.Moves[:min(len(plan.Moves), 15)] {
			c.say("  " + one.Name + ", " + c.bytes(one.Bytes) + ": " + c.whereText(one.From) + " → " + c.whereText(one.To))
		}
		if more := len(plan.Moves) - 15; more > 0 {
			c.say("  " + fmt.Sprintf(c.tr("и ещё %d", "and %d more"), more))
		}
	}
	if plan.Reconnects {
		c.say(c.tr("VPN переподключится, это несколько секунд", "The VPN connects again, which takes some seconds"))
	}
}

// makePlan is the part that plan and apply share.
func (c *cli) makePlan(args []string) (*app, *changes, error) {
	steps, err := c.steps(args)
	if err != nil {
		return nil, nil, err
	}
	a, err := c.load()
	if err != nil {
		return nil, nil, err
	}
	plan, err := c.try(steps)
	if err == nil {
		err = c.weigh(a, plan)
	}
	return a, plan, err
}

func (c *cli) plan(args []string) error {
	a, plan, err := c.makePlan(args)
	if err != nil {
		return err
	}
	if c.json {
		return c.print(plan)
	}
	c.tellPlan(a, plan)
	if plan.before == plan.after {
		c.say(c.tr("Менять нечего", "There is nothing to change"))
	} else {
		c.note(c.tr("Пока ничего не изменилось. Сделать: vpnhub apply с теми же командами", "Nothing is changed yet. To do it: vpnhub apply with the same commands"))
	}
	return nil
}

// kept is the last plan as the service keeps it for undo.
type kept struct {
	At       time.Time `json:"at"`
	Commands []string  `json:"commands"`
	Before   any       `json:"before"`
	After    any       `json:"after"`
	Takes    takes     `json:"takes"`
}

// withoutKeys leaves out what no plan changes and what must not live longer than its hub or file.
func withoutKeys(state string) map[string]any {
	out := decoded(state)
	delete(out, "shared") // tells when a line was changed: to take it back is one more change
	for list, key := range map[string]string{"hubs": "token", "own": "core", "subs": "url"} {
		all, _ := out[list].([]any)
		for _, one := range all {
			if one, ok := one.(map[string]any); ok {
				delete(one, key)
			}
		}
	}
	for _, key := range []string{"proxy", "guests"} {
		if door, ok := out[key].(map[string]any); ok {
			delete(door, "password")
		}
	}
	return out
}

func (c *cli) apply(args []string) error {
	limit, err := c.limit(45 * time.Second)
	if err != nil {
		return err
	}
	a, plan, err := c.makePlan(args)
	if err != nil {
		return err
	}
	c.tellPlan(a, plan)
	done := func(applied bool) error {
		if c.json {
			return c.print(struct {
				*changes
				Applied bool `json:"applied"`
			}{plan, applied})
		}
		return nil
	}
	if sameState(plan.before, plan.after) {
		c.say(c.tr("Менять нечего", "There is nothing to change"))
		return done(false)
	}
	if err := c.sure("Сделать так?", "Do it?"); err != nil {
		return err
	}
	for try := 0; ; try++ {
		saved := false
		if err := c.ask("save", map[string]string{"state": plan.after, "after": client.Revision(plan.before)}, &saved); err != nil {
			return err
		}
		if saved {
			break
		}
		if try == 10 {
			return errChanging
		}
		next, err := c.try(commandsOf(plan)) // somebody has changed something meanwhile
		if err != nil {
			return err
		}
		plan.before, plan.after, plan.takes = next.before, next.after, next.takes
	}
	last := kept{time.Now().UTC().Truncate(time.Second), commandsOf(plan), withoutKeys(plan.before), withoutKeys(plan.after), plan.takes}
	text, err := json.Marshal(last)
	if err == nil {
		err = c.ask("keepPlan", string(text), nil)
	}
	if err != nil {
		return err
	}
	if err := c.take(plan.takes); err != nil {
		return err
	}
	if c.view(a).working {
		if _, trouble := c.waitWorking(limit); trouble != nil {
			told := &problem{}
			if errors.As(trouble, &told) && told.id == "off" { // the person has turned it off
				return trouble
			}
			if _, err := c.takeBack(); err != nil {
				return errors.Join(trouble, err)
			}
			_, _ = c.waitWorking(20 * time.Second)
			return &problem{failed, "taken_back", c.tr("с этими изменениями VPN не заработал, поэтому всё возвращено как было. Причина: ", "the VPN did not work with these changes, so everything is as before. The reason: ") + trouble.Error()}
		}
	}
	if !reflect.DeepEqual(needsIn(decoded(plan.before)), needsIn(decoded(plan.after))) {
		c.shareSoon()
	}
	c.say(c.tr("Готово. Вернуть как было: vpnhub undo", "Done. To go back: vpnhub undo"))
	return done(true)
}

func commandsOf(plan *changes) (list []string) {
	for _, step := range plan.Steps {
		list = append(list, step.Command)
	}
	return list
}

// takeBack undoes the last plan and gives its commands.
func (c *cli) takeBack() ([]string, error) {
	text := ""
	if err := c.ask("read", client.LastPlan, &text); err != nil {
		return nil, err
	}
	if text == "" {
		return nil, c.failed("no_plan", "возвращать нечего: vpnhub apply ещё ничего не менял", "there is nothing to go back to: vpnhub apply has changed nothing yet")
	}
	var last kept
	reader := json.NewDecoder(strings.NewReader(text))
	reader.UseNumber()
	if err := reader.Decode(&last); err != nil {
		return nil, err
	}
	shares := false
	err := c.edit(last.Takes, func(state map[string]any) {
		now := needsIn(state)
		revert(state, last.Before, last.After)
		next := needsIn(state)
		for _, id := range slices.Sorted(maps.Keys(merged(now, next))) {
			if now[id] != next[id] {
				touch(state, id)
				shares = true
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if shares {
		c.shareSoon()
	}
	return last.Commands, c.ask("keepPlan", "", nil)
}

func merged[V any](a, b map[string]V) map[string]V {
	out := maps.Clone(b)
	if out == nil {
		out = map[string]V{}
	}
	maps.Copy(out, a)
	return out
}

// revert puts back what a plan has changed and leaves alone what was changed since then. A map is changed in its place.
func revert(now, before, after any) any {
	if reflect.DeepEqual(before, after) {
		return now
	}
	from, a := after.(map[string]any)
	to, b := before.(map[string]any)
	if here, ok := now.(map[string]any); ok && (a || after == nil) && (b || before == nil) {
		for key := range merged(from, to) {
			if value := revert(here[key], to[key], from[key]); value == nil {
				delete(here, key)
			} else {
				here[key] = value
			}
		}
		return here
	}
	if reflect.DeepEqual(now, after) {
		return before
	}
	here, isList := now.([]any)
	gone, a := after.([]any)
	back, b := before.([]any)
	if !isList || !a && after != nil || !b && before != nil {
		return now
	}
	at := func(list []any, one any) int {
		return slices.IndexFunc(list, func(other any) bool {
			mine, a := one.(map[string]any)
			theirs, b := other.(map[string]any)
			if a && b && mine["id"] != nil {
				return mine["id"] == theirs["id"]
			}
			return reflect.DeepEqual(one, other)
		})
	}
	out := []any{}
	for _, one := range here {
		was, is := at(back, one), at(gone, one)
		if was >= 0 && is >= 0 {
			one = revert(one, back[was], gone[is])
		}
		if was >= 0 || is < 0 {
			out = append(out, one)
		}
	}
	for _, one := range back {
		if at(gone, one) < 0 && at(out, one) < 0 {
			out = append(out, one)
		}
	}
	return out
}

func (c *cli) undo(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	commands, err := c.takeBack()
	if err != nil {
		return err
	}
	if c.json {
		return c.print(map[string]any{"undone": commands})
	}
	c.say(c.tr("Всё как было до этих команд:", "Everything is as it was before these commands:"))
	for _, one := range commands {
		c.say("  " + one)
	}
	return nil
}
