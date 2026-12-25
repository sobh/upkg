// Package ui sets up what upkg prints and how: the output format, the
// terminal, the human style, and the messages on stderr.
package ui

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/color"
	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/term"
	"github.com/sobh/upkg/internal/theme"
)

// Formats.
const (
	Human = "human"
	Text  = "text"
	JSON  = "json"
	Auto  = "auto" // human on a terminal, else text
)

// FieldStyle is a field's style, or a field.value's.
type FieldStyle struct {
	Key  string
	Spec color.Spec
}

// spec returns a style of a foreground and attributes: bold, dim, italic,
// or underline.
func spec(foreground string, attributes ...string) color.Spec {
	s := color.Spec{Foreground: foreground}
	for _, attribute := range attributes {
		switch attribute {
		case "bold":
			s.Bold = true
		case "dim":
			s.Dim = true
		case "italic":
			s.Italic = true
		case "underline":
			s.Underline = true
		}
	}
	return s
}

// defaultStyles are each field's style in human output, in the theme's
// roles, empty for the terminal's own; zebra the shaded rows', and key
// info's field names'. [style.fields] adds to them or changes them, and
// header sets the headers'.
var defaultStyles = []FieldStyle{
	{"zebra", color.Spec{Background: "zebra"}}, {"key", spec("key")},
	{"name", spec("accent", "bold")}, {"package", spec("accent", "bold")}, {"version", spec("value")},
	{"repository", spec("info")}, {"origin", spec("info")}, {"size", spec("value")},
	{"path", spec("value")}, {"description", color.Spec{}}, {"license", spec("note")},
	{"url", spec("link")}, {"source", color.Spec{Underline: true}}, {"depends", spec("muted")},
	{"explicit", spec("value")}, {"outdated", spec("warn")}, {"aur_votes", spec("note")},
	{"aur_popularity", spec("good")}, {"arch_installs", spec("good")}, {"debian_installs", spec("good")},
	{"rank", spec("good", "bold")}, {"worth", spec("good")},
	// apply's actions: good adds, value only records, warn is drift, bad
	// removes or fails, muted leaves alone.
	{"action.install", spec("good", "bold")}, {"action.install-dep", spec("good")},
	{"action.mark", spec("value", "bold")}, {"action.mark-dep", spec("value")},
	{"action.drift", spec("warn", "bold")}, {"action.remove", spec("bad", "bold")},
	{"action.keep", spec("muted")}, {"action.absent", spec("muted")},
	{"action.ambiguous", spec("accent", "bold")}, {"action.unknown", spec("bad", "bold")},
	{"installed", spec("good")}, {"totals", spec("accent", "bold")},
	{"grows", spec("bad")}, {"shrinks", spec("good")},
	// config's: what you set stands out, the defaults do not.
	{"setting", color.Spec{Bold: true}}, {"from.environment", spec("warn", "bold")},
	{"from.default", spec("muted")},
	// Icons' own colors, where not their cells': what they mean, and the
	// systems' brand colors among the terminal's 16, by hue. Emoji keep
	// theirs.
	{"icon.installed.yes", spec("good")}, {"icon.installed.no", spec("muted")},
	{"icon.explicit.yes", spec("info")}, {"icon.explicit.no", spec("muted")},
	{"icon.outdated.none", spec("good")}, {"icon.outdated.update", spec("info")},
	{"icon.outdated.flagged", spec("warn")},
	{"icon.origin.community", spec("warn")}, {"icon.origin.local", spec("note")},
	{"icon.system.arch", spec("bright-blue")}, {"icon.system.void", spec("green")},
	{"icon.system.debian", spec("red")}, {"icon.system.fedora", spec("blue")},
	{"icon.system.openbsd", spec("yellow")},
}

// Defaults are the values of the settings Setup reads, when not set.
var Defaults = map[string]string{
	"output": Auto, "search_order": "last", "table": "box", "footer": "4", "links": "auto",
	"style.color": Auto, "style.theme": Auto, "style.icons.show": Auto, "style.icons.set": "emoji", "style.icons.alone": "action,installed,explicit,outdated,origin,rank,worth", "style.icons.nerd": "wide", "style.icons.info": "false", "style.dark": "dark", "style.light": "light",
	"style.heatmap": strings.Join(Heatable, ","),
}

// Heatable are the columns a heatmap can color: sizes, where big is hot,
// and popularity and rank, where high is cool, as it is good.
var Heatable = []string{"size", "rank", "worth", "aur_votes", "aur_popularity", "arch_installs", "debian_installs"}

// defaultLabels are the human headers' labels; [style.labels] adds to them.
const defaultLabels = "repository=REPO:installed=INS"

// UI is how upkg prints.
type UI struct {
	Format      string
	Style       output.Style
	Out, Err    io.Writer
	SearchOrder string // first or last: where search's most relevant go
	// Terminal is what the terminal can do, and Depth the colors human
	// output uses: style.color, capped by the terminal; None when piped.
	Terminal term.Facts
	Depth    color.Depth
	// Background is the terminal's, dark or light, and why upkg thinks so;
	// Theme the theme human output uses, and where it is.
	Background, BackgroundWhy string
	Theme                     *theme.Theme
	// IconSet is the icon set human output uses, and why; IconWidths the
	// columns the terminal was measured to give its icons, nil when not.
	IconSet, IconSetWhy string
	IconWidths          map[string]int
	// Warnings are settings upkg cannot use and leaves out, such as a style
	// it cannot read.
	Warnings []string

	info, failure, reset string // the messages' SGR sequences
	dim, command         string // the dry runs'
}

// Terminal tells whether a stream is a terminal, its width, and, asked,
// whether its background is dark or light.
type Terminal struct {
	IsTerminal func(*os.File) bool
	Width      func() int
	Background func() (background, why string) // nil: not asked
	// Measure asks the columns the terminal moves the cursor for each
	// text: nil when it does not answer. nil: not asked.
	Measure func(texts []string) map[string]int
}

// RealTerminal asks the system.
var RealTerminal = Terminal{IsTerminal: isTerminal, Width: ttyWidth, Background: term.QueryBackground,
	Measure: term.MeasureWidths}

// Problem is a setting upkg cannot use; Code is the exit code.
type Problem struct {
	Message string
	Code    int
}

func (p *Problem) Error() string { return p.Message }

// Setup reads the format from -o, else UPKG_OUTPUT, else auto: human on a
// terminal and text otherwise; then the human style from the settings and
// the terminal.
func Setup(formatOption string, s config.Settings, environ []string, tty Terminal) (*UI, error) {
	env := environMap(environ)
	stdoutTerminal := tty.IsTerminal(os.Stdout)
	u := &UI{Out: os.Stdout, Err: os.Stderr, Terminal: term.Detect(env)}
	u.Format = formatOption
	if u.Format == "" {
		u.Format = s.Get("output")
	}
	if u.Format == "" || u.Format == Auto {
		u.Format = Text
		if stdoutTerminal {
			u.Format = Human
		}
	}
	switch u.Format {
	case Human, Text, JSON:
	default:
		return nil, &Problem{fmt.Sprintf("Unknown output format: %s (auto, human, text, or json)", u.Format), 1}
	}
	u.SearchOrder = s.Or("search_order", Defaults["search_order"])
	if u.SearchOrder != "first" && u.SearchOrder != "last" {
		return nil, &Problem{fmt.Sprintf("Unknown search order: %s (first or last)", s.Get("search_order")), 1}
	}
	table := s.Or("table", Defaults["table"])
	if table != "box" && table != "plain" {
		return nil, &Problem{fmt.Sprintf("Unknown table style: %s (box or plain)", table), 1}
	}

	// The header is repeated at the bottom of a table over this many rows.
	footer, err := strconv.Atoi(s.Or("footer", Defaults["footer"]))
	if err != nil || footer < 0 {
		return nil, &Problem{fmt.Sprintf("Bad footer: %s (a number of rows)", s.Get("footer")), 1}
	}

	// The terminal's width: COLUMNS when exported, else asked.
	width := atoi(env["COLUMNS"])
	if stdoutTerminal && width == 0 {
		width = tty.Width()
	}
	u.Style = output.Style{
		Box:     table == "box",
		Unicode: u.Terminal.UTF8,
		Width:   width,
		Labels:  overlay(pairs(defaultLabels), s.Table("style.labels")),
		Footer:  footer,
	}
	human := stdoutTerminal && u.Format == Human
	// Links in terminals that show them; the Linux console would print them.
	if human {
		switch s.Or("links", Defaults["links"]) + "/" + env["TERM"] {
		case "auto/linux", "auto/dumb", "auto/":
		default:
			u.Style.Links = s.Get("links") != "off"
		}
	}
	if show := s.Or("style.icons.show", Defaults["style.icons.show"]); show != Auto && show != "off" {
		return nil, &Problem{fmt.Sprintf("Unknown style.icons.show: %s (auto or off)", show), 1}
	}
	nerd := s.Or("style.icons.nerd", Defaults["style.icons.nerd"])
	if nerd != "wide" && nerd != "narrow" {
		return nil, &Problem{fmt.Sprintf("Unknown style.icons.nerd: %s (wide or narrow)", nerd), 1}
	}
	if set := s.Or("style.icons.set", Defaults["style.icons.set"]); set != Auto && IconSets[set] == nil {
		return nil, &Problem{fmt.Sprintf("Unknown style.icons.set: %s (auto, nerd, emoji, or unicode)", set), 1}
	}
	// The colors: style.color, else the terminal's, capped by what the
	// terminal can show.
	depth := u.Terminal.Depth
	if name := s.Or("style.color", Defaults["style.color"]); name != Auto {
		set, ok := color.Depths[name]
		if !ok {
			return nil, &Problem{fmt.Sprintf("Unknown style.color: %s (auto, truecolor, 256, 16, mono, or off)", name), 1}
		}
		depth = min(set, u.Terminal.Max)
	}
	// Icons don't need colors: the set's and the settings' now, the theme's
	// with it below.
	if human {
		u.IconSet, u.IconSetWhy = iconSet(s, u.Terminal)
		u.Style.Icons = icons(u.IconSet, s, nil)
		u.Style.NarrowNerd = nerd == "narrow"
		u.Style.TitleIcons = s.Get("style.icons.info") == "true"
		if alone := s.Or("style.icons.alone", Defaults["style.icons.alone"]); u.Style.Icons != nil && alone != "off" {
			u.Style.Alone = map[string]bool{}
			for _, field := range strings.Split(alone, ",") {
				u.Style.Alone[field] = true
			}
		}
	}
	// The icons' widths, as the terminal moves the cursor for them, asked
	// only with stdin a terminal too, once the icons are known.
	measure := func() {
		if !human || u.Style.Icons == nil || tty.Measure == nil || !tty.IsTerminal(os.Stdin) {
			return
		}
		var texts []string
		seen := map[string]bool{}
		for _, icon := range u.Style.Icons {
			if icon != "" && !seen[icon] {
				seen[icon] = true
				texts = append(texts, icon)
			}
		}
		sort.Strings(texts)
		u.IconWidths = tty.Measure(texts)
		output.SetMeasured(u.IconWidths)
	}
	if depth == color.None {
		measure()
		return u, nil
	}
	if human {
		u.Depth = depth
		u.setTheme(s, env, tty.IsTerminal(os.Stdin), tty.Background)
		names := u.Theme.Names
		// [style.roles] over the theme's, which may name its palette and
		// its own roles.
		base := maps.Clone(names.Styles)
		for _, role := range slices.Sorted(maps.Keys(s.Table("style.roles"))) {
			spec, err := color.DecodeText(s.Get("style.roles." + role))
			if err != nil {
				continue
			}
			style, err := spec.Resolve(color.Names{Colors: names.Colors, Styles: base})
			if err != nil {
				u.Warnings = append(u.Warnings, fmt.Sprintf("style.roles.%s: %v (%s)", role, err, colorChoices(names)))
				continue
			}
			names.Styles[role] = style
		}
		defaults := map[string]color.Spec{}
		for _, d := range defaultStyles {
			defaults[d.Key] = d.Spec
		}
		// header, zebra, and key are the headers', the shaded rows', and
		// info's field names' styles, not fields'; an empty zebra shades none.
		defaults["header"] = color.Spec{Foreground: "header", Underline: !u.Style.Box}
		specs := maps.Clone(defaults)
		for field, text := range s.Table("style.fields") {
			if spec, err := color.DecodeText(text); err == nil {
				specs[field] = spec
			}
		}
		colors := map[string]string{}
		for field, spec := range specs {
			style, err := spec.Resolve(names)
			if err != nil {
				u.Warnings = append(u.Warnings, fmt.Sprintf("style.fields.%s: %v (%s)", field, err, colorChoices(names)))
				style, _ = defaults[field].Resolve(names)
			}
			colors[field] = style.SGR(depth)
		}
		u.Style.Head, u.Style.Zebra, u.Style.Key = colors["header"], colors["zebra"], colors["key"]
		delete(colors, "header")
		delete(colors, "zebra")
		delete(colors, "key")
		u.Style.Colors = colors
		u.Style.Heat = u.heat(s, names, depth)
		u.Style.Icons = icons(u.IconSet, s, u.Theme)
		measure()
		u.dim, u.command, u.reset = "\x1b[2m", "\x1b[33m", "\x1b[0m"
		if depth == color.Mono {
			u.Style.Mono, u.command = true, ""
		}
	}
	// Messages: bold cyan and red, or, without colors, bold alone.
	if tty.IsTerminal(os.Stderr) {
		u.info, u.failure = "\x1b[1;36m", "\x1b[1;31m"
		if depth == color.Mono {
			u.info, u.failure = "\x1b[1m", "\x1b[1m"
		}
		if u.reset == "" {
			u.reset = "\x1b[0m"
		}
	}
	return u, nil
}

// colorChoices returns what a color may be, for a style upkg cannot
// read: the 16, the 256-color palette, 24-bit, and the theme's roles and
// palette by name.
func colorChoices(names color.Names) string {
	roles := slices.Sorted(maps.Keys(names.Styles))
	palette := slices.Sorted(maps.Keys(names.Colors))
	choices := "colors: the 16, such as red or bright-blue; color16 to color255; #rrggbb; roles: " +
		strings.Join(roles, ", ")
	if len(palette) > 0 {
		choices += "; palette: " + strings.Join(palette, ", ")
	}
	return choices
}

// heat returns the heatmaps' ramps, by column: style.heatmap's columns but
// those style.fields colors, from heat-low to heat-high, high to low where
// high is good. On 16 colors, three steps, the middle the field's own.
func (u *UI) heat(s config.Settings, names color.Names, depth color.Depth) map[string][]string {
	columns := s.Or("style.heatmap", Defaults["style.heatmap"])
	if columns == "off" {
		return nil
	}
	low, _ := color.Spec{Foreground: "heat-low"}.Resolve(names)
	high, _ := color.Spec{Foreground: "heat-high"}.Resolve(names)
	var ramp []string
	if depth == color.Basic {
		ramp = []string{low.SGR(depth), "", high.SGR(depth)}
	} else {
		ramp = color.Ramp(low, high, 16, depth)
	}
	if ramp == nil {
		return nil
	}
	heat := map[string][]string{}
	for _, field := range strings.Split(columns, ",") {
		switch {
		case !slices.Contains(Heatable, field):
			u.Warnings = append(u.Warnings, fmt.Sprintf("style.heatmap: not a column of numbers: %s (%s, or off)", field, strings.Join(Heatable, ", ")))
		case s.Get("style.fields."+field) != "":
		case field == "size":
			heat[field] = ramp
		default:
			heat[field] = slices.Clone(ramp)
			slices.Reverse(heat[field])
		}
	}
	return heat
}

// Info prints a message on stderr.
func (u *UI) Info(format string, args ...any) {
	fmt.Fprintf(u.Err, "%supkg:%s %s\n", u.info, u.messageReset(), fmt.Sprintf(format, args...))
}

// Confirm asks a yes-or-no question on stderr, yes by default, and reads
// the answer from in: an empty line or one starting with y is yes; the end
// of the input is no.
func (u *UI) Confirm(in io.Reader, question string) bool {
	fmt.Fprintf(u.Err, "%supkg:%s %s [Y/n] ", u.info, u.messageReset(), question)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		fmt.Fprintln(u.Err)
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "" || strings.HasPrefix(answer, "y")
}

// Error prints an error on stderr.
func (u *UI) Error(format string, args ...any) {
	fmt.Fprintf(u.Err, "%supkg: error:%s %s\n", u.failure, u.messageReset(), fmt.Sprintf(format, args...))
}

func (u *UI) messageReset() string {
	if u.info == "" {
		return ""
	}
	return "\x1b[0m"
}

// DryRunStyle returns the dry run's label, command, and reset sequences.
func (u *UI) DryRunStyle() (dim, command, reset string) {
	if u.dim == "" {
		return "", "", ""
	}
	return u.dim, u.command, u.reset
}

// SetTheme picks the theme, as Setup does, for config's commands, which
// print it whatever the output.
func (u *UI) SetTheme(s config.Settings, environ []string, stdinTerminal bool, ask func() (string, string)) {
	u.setTheme(s, environMap(environ), stdinTerminal, ask)
}

// setTheme picks the theme: style.theme, else, for auto, style.dark or
// style.light by the background: the environment's word on it, else the
// terminal's answer, asked only with stdin a terminal too. A theme that
// is not there is a warning, and the built-in one of the background.
func (u *UI) setTheme(s config.Settings, env map[string]string, stdinTerminal bool, ask func() (string, string)) {
	name := s.Or("style.theme", Defaults["style.theme"])
	if name == Auto {
		u.Background, u.BackgroundWhy = term.Background(env)
		if u.Background == "" && stdinTerminal && ask != nil {
			u.Background, u.BackgroundWhy = ask()
		}
		if u.Background == "" {
			u.Background, u.BackgroundWhy = "dark", "nothing says otherwise"
		}
		name = s.Or("style."+u.Background, u.Background)
	}
	dirs := []string{filepath.Join(filepath.Dir(config.UserFile(environ(env))), "themes"), "/etc/upkg/themes"}
	t, problems := theme.Load(name, dirs)
	for _, p := range problems {
		u.Warnings = append(u.Warnings, p.Error())
	}
	if t == nil {
		fallback := "dark"
		if u.Background == "light" {
			fallback = "light"
		}
		t, _ = theme.Load(fallback, nil)
	}
	u.Theme = t
}

// environ returns an environment map as KEY=value entries.
func environ(env map[string]string) []string {
	var entries []string
	for key, value := range env {
		entries = append(entries, key+"="+value)
	}
	return entries
}

// DefaultLabels returns the built-in labels, in order.
func DefaultLabels() [][2]string { return orderedPairs(defaultLabels) }

// DefaultStyles returns the built-in styles, in order, with the headers' in
// a box.
func DefaultStyles() []FieldStyle {
	return append(slices.Clone(defaultStyles), FieldStyle{"header", spec("header")})
}

// orderedPairs reads field=value pairs separated by colons, in order.
func orderedPairs(spec string) [][2]string {
	var list [][2]string
	for _, pair := range strings.Split(spec, ":") {
		if key, value, found := strings.Cut(pair, "="); found && key != "" {
			list = append(list, [2]string{key, value})
		}
	}
	return list
}

// overlay sets entries over defaults, and returns them.
func overlay(defaults, entries map[string]string) map[string]string {
	for key, value := range entries {
		defaults[key] = value
	}
	return defaults
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func environMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		if key, value, found := strings.Cut(entry, "="); found {
			env[key] = value
		}
	}
	return env
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// ttyWidth asks stty for the terminal's width, as the shell version does:
// portable to every system upkg runs on.
func ttyWidth() int {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 0
	}
	defer tty.Close()
	cmd := exec.Command("stty", "size")
	cmd.Stdin = tty
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return 0
	}
	return atoi(fields[1])
}

// pairs reads field=value pairs separated by colons; later ones win.
func pairs(spec string) map[string]string {
	m := map[string]string{}
	for _, pair := range strings.Split(spec, ":") {
		if key, value, found := strings.Cut(pair, "="); found && key != "" {
			m[key] = value
		}
	}
	return m
}

// IconKeys are the icons a set has, in the order config defaults writes
// them: by field.value, or by field; outdated.update and outdated.flagged
// are also an out-of-date version's, update's first; header.FIELD a
// column's header's;
// and system.NAME the repository's on that system.
var IconKeys = []string{
	"action.install", "action.install-dep", "action.mark", "action.mark-dep", "action.drift",
	"action.remove", "action.keep", "action.absent", "action.ambiguous", "action.unknown",
	"installed.yes", "installed.no", "explicit.yes", "explicit.no", "outdated.none", "outdated.update", "outdated.flagged", "totals",
	"origin.community", "origin.local", "system.arch", "system.void", "system.debian", "system.fedora", "system.openbsd",
	"header.name", "header.package", "header.version", "header.repository", "header.installed",
	"header.explicit", "header.description", "header.size", "header.license", "header.url",
	"header.depends", "header.source", "header.path", "header.action", "header.arch_installs",
	"header.debian_installs", "header.aur_votes", "header.aur_popularity", "header.rank",
	"header.outdated", "header.origin", "header.worth",
}

// IconSets are the icon sets by name. unicode's are in every UTF-8 font;
// emoji's show as emoji without a variation selector, which terminals
// width differently, and stand for the systems by their mascots and marks; nerd's are Nerd Font glyphs, the
// systems' logos among them.
var IconSets = map[string]map[string]string{
	"unicode": {
		"action.install": "+", "action.install-dep": "+", "action.mark": "✓", "action.mark-dep": "·",
		"action.drift": "~", "action.remove": "✗", "action.keep": "=", "action.absent": "∅",
		"action.ambiguous": "?", "action.unknown": "!",
		"installed.yes": "✓", "installed.no": "·", "explicit.yes": "✓", "explicit.no": "·", "outdated.none": "=", "outdated.update": "↑", "outdated.flagged": "⚑",
		"totals": "Σ",
	},
	"emoji": {
		"action.install": "📥", "action.install-dep": "📎", "action.mark": "📌", "action.mark-dep": "🔗",
		"action.drift": "🔀", "action.remove": "❌", "action.keep": "🔒", "action.absent": "🚫",
		"action.ambiguous": "❓", "action.unknown": "❗",
		"installed.yes": "✅", "installed.no": "🔳", "explicit.yes": "📌", "explicit.no": "🔗", "outdated.none": "✅", "outdated.update": "⏳", "outdated.flagged": "🚩",
		"totals":           "📊",
		"origin.community": "👥", "origin.local": "🏠",
		"system.arch": "🗼", "system.void": "🌀", "system.debian": "🍥", "system.fedora": "🎩",
		"system.openbsd": "🐡",
		"header.name":    "🔖", "header.package": "📦", "header.version": "🔢", "header.repository": "📚",
		"header.installed": "💾", "header.explicit": "📌", "header.description": "📝", "header.size": "📏",
		"header.license": "📜", "header.url": "🔗", "header.depends": "🧩", "header.source": "💻", "header.path": "📁",
		"header.action": "🎬", "header.arch_installs": "🗼", "header.debian_installs": "🍥", "header.aur_votes": "👍",
		"header.aur_popularity": "🔥", "header.rank": "🏆", "header.outdated": "⏰", "header.origin": "🧭", "header.worth": "💎",
	},
	"nerd": {
		"action.install": "\uf067", "action.install-dep": "\uf0c1", "action.mark": "\uf00c", "action.mark-dep": "\uf0c1",
		"action.drift": "\uf071", "action.remove": "\uf1f8", "action.keep": "\uf023", "action.absent": "\uf05e",
		"action.ambiguous": "\uf128", "action.unknown": "\uf12a",
		"installed.yes": "\uf00c", "installed.no": "\uf10c", "explicit.yes": "\uf08d", "explicit.no": "\uf0c1", "outdated.none": "\uf058", "outdated.update": "\U000f06b0", "outdated.flagged": "\uf024",
		"totals": "\uf080", "origin.community": "\uf0c0", "origin.local": "\uf015",
		"system.arch": "\uf303", "system.void": "\uf32e", "system.debian": "\uf306", "system.fedora": "\uf30a",
		"system.openbsd": "\uf328",
		"header.name":    "\uf02b", "header.package": "\uf187", "header.version": "\uf292",
		"header.repository": "\uf1c0", "header.installed": "\uf019", "header.explicit": "\uf08d",
		"header.description": "\uf036", "header.size": "\uf0a0", "header.license": "\uf0e3",
		"header.url": "\uf0c1", "header.depends": "\uf0e8", "header.source": "\uf121", "header.path": "\uf07b",
		"header.action": "\uf0e7", "header.arch_installs": "\uf303", "header.debian_installs": "\uf306",
		"header.aur_votes": "\uf164", "header.aur_popularity": "\uf06d", "header.rank": "\uf091",
		"header.outdated": "\uf017", "header.origin": "\uf14e", "header.worth": "\uf219",
	},
}

// IconSet picks the icon set, as Setup does, for config terminal.
func IconSet(s config.Settings, f term.Facts) (set, why string) { return iconSet(s, f) }

// iconSet picks the icon set, or off: none for style.icons.show off, nor,
// for auto, where the terminal cannot show them: without UTF-8, or on the
// Linux console, whose fonts have few symbols; else style.icons.set, or,
// for auto, nerd on terminals that bundle Nerd Font symbols, unicode on
// the rest. It returns the set and why.
func iconSet(s config.Settings, f term.Facts) (set, why string) {
	set = s.Or("style.icons.set", Defaults["style.icons.set"])
	switch {
	case s.Or("style.icons.show", Defaults["style.icons.show"]) == "off":
		return "off", "style.icons.show is off"
	case !f.UTF8:
		return "off", "the locale is not UTF-8"
	case f.Term == "linux":
		return "off", "the Linux console's fonts have few symbols"
	case set != Auto && s.Get("style.icons.set") == "":
		return set, "the default"
	case set != Auto:
		return set, "style.icons.set is " + set
	case f.Program == "ghostty" || f.Program == "WezTerm":
		return "nerd", f.Program + " has Nerd Font symbols"
	}
	return "unicode", "a UTF-8 terminal"
}

// icons returns the icons of a set, with the theme's and the settings'
// over them; nil for none.
func icons(set string, s config.Settings, t *theme.Theme) map[string]string {
	if set == "off" {
		return nil
	}
	m := map[string]string{}
	for key, icon := range IconSets[set] {
		m[key] = icon
	}
	if t != nil {
		for key, icon := range t.Icons {
			m[key] = icon
		}
	}
	for key, icon := range s.Table("style.icons") {
		if key != "set" && key != "show" && key != "alone" && key != "nerd" && key != "info" {
			m[key] = icon
		}
	}
	return m
}
