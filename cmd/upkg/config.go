package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sobh/upkg/internal/color"
	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/term"
	"github.com/sobh/upkg/internal/theme"
	"github.com/sobh/upkg/internal/ui"
	"github.com/spf13/cobra"
)

// configTree is upkg config and its commands.
func (a *app) configTree() *cobra.Command {
	cfg := a.parent("config [COMMAND]", "Print the settings, or get, write out, or edit them", details{
		long: `Print every setting, its environment variable, the value upkg uses, and
where it comes from: the environment, ~/.config/upkg/config.toml (under
XDG_CONFIG_HOME when set), /etc/upkg/config.toml, or upkg's default, in that
order of precedence.`,
		example: `  upkg config
  upkg config get table
  upkg config defaults
  upkg config edit`}, func() int { return a.showConfig() })
	cfg.AddGroup(catCommands)
	get := a.command("get SETTING...", "Print settings' values, a line each", details{
		long: `Print the values of settings, a line each, for scripts. A setting is named
by its key, such as columns.ls, or its environment variable, with or without
UPKG_ and in any case, such as ls_columns.`,
		example: `  upkg config get table
  upkg config get columns.ls style.labels.repository`}, a.completeSettings, a.getConfig)
	defaults := a.command("defaults", "Print every setting at its default, as a config.toml", details{
		long: `Print every setting at its default, as a config.toml whose lines are commented
out, each with what it sets: a file to start from, or to compare with
config current.`,
		example: `  upkg config defaults > ~/.config/upkg/config.toml
  diff <(upkg config defaults) <(upkg config current)`}, nil,
		func(args []string) int { return a.writeConfig(args, false) })
	current := a.command("current", "Print the settings upkg uses now, as a config.toml", details{
		long: `Print the settings upkg uses now, as a config.toml: what is set, from the
environment and the config files, with where it comes from, and the rest at
its defaults, commented out. The environment's own settings, such as
UPKG_HOST, are named at the top, never set.`,
		example: `  upkg config current > config.toml`}, nil,
		func(args []string) int { return a.writeConfig(args, true) })
	edit := a.command("edit", "Edit your config.toml, then check it", details{
		long: `Open ~/.config/upkg/config.toml in VISUAL, else EDITOR, else vi, making it
from config defaults when there is none; then check it, and name its
problems.`,
		example: `  upkg config edit
  EDITOR=nano upkg config edit`}, nil, a.editConfig)
	terminal := a.command("terminal", "Print what upkg finds the terminal can do", details{
		long: `Print what upkg finds the terminal can do: its program, the colors it shows
and the most it can, whether it takes UTF-8, and the colors human output
uses, which style.color asks for and the terminal caps.`,
		example: `  upkg config terminal`}, nil, a.showTerminal)
	themeCmd := a.command("theme [NAME]", "Print a theme's file, by default the one in use", details{
		long: `Print a theme's file: the theme in use, or NAME's, from ~/.config/upkg/themes/,
/etc/upkg/themes/, or built in (dark, light). Its text is a file to start
your own from.`,
		example: `  upkg config theme
  upkg config theme light > ~/.config/upkg/themes/paper.toml`}, values(
		"dark\tthe built-in dark theme", "light\tthe built-in light theme"), a.showTheme)
	cfg.AddCommand(in(catCommands, get, defaults, current, edit, terminal, themeCmd)...)
	return cfg
}

// configFields are config's columns: env is the setting's environment
// variable, and from is where the value comes from.
var configFields = []string{"setting", "env", "value", "from"}

// getConfig prints settings' values, a line each.
func (a *app) getConfig(args []string) int {
	if len(args) == 0 {
		return a.usage("Name a setting; the settings: %s", strings.Join(settingNames(), ", "))
	}
	var names []string
	for _, arg := range args {
		name := a.settingName(arg)
		if name == "" {
			return a.usage("Unknown setting: %s; the settings: %s", arg, strings.Join(settingNames(), ", "))
		}
		names = append(names, name)
	}
	for _, name := range names {
		value, _ := a.setting(name)
		if k, _ := config.Lookup(name); k.Kind == config.Styles {
			value = tomlStyle(value)
		}
		a.ui.Out.Write([]byte(value + "\n"))
	}
	return a.badSetting
}

// showConfig prints every setting, and each entry of a table that is set:
// its value, and where the value comes from.
func (a *app) showConfig() int {
	var rows [][]string
	for _, k := range config.Keys {
		if !k.IsTable() {
			value, source := a.setting(k.Name)
			rows = append(rows, []string{k.Name, k.Env, value, source})
			continue
		}
		entries := a.tableSettings(k.Name)
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value, source := a.setting(k.Name + "." + key)
			if k.Kind == config.Styles {
				value = tomlStyle(value)
			}
			rows = append(rows, []string{k.Name + "." + key, "", value, source})
		}
	}
	if code := a.done(a.render(output.Table{Fields: configFields, Rows: rows}, false, a.columnsFor("", ""))); code != exitOK {
		return code
	}
	return a.badSetting
}

// tableSettings returns a table's entries, without the settings named
// under it, as style.icons.set and .show under style.icons.
func (a *app) tableSettings(table string) map[string]string {
	entries := a.settings.Table(table)
	for key := range entries {
		if k, _ := config.Lookup(table + "." + key); !k.IsTable() {
			delete(entries, key)
		}
	}
	return entries
}

// settingNames returns the settings' names, tables' as TABLE.KEY.
func settingNames() []string {
	var names []string
	for _, k := range config.Keys {
		if k.IsTable() {
			names = append(names, k.Name+".KEY")
		} else {
			names = append(names, k.Name)
		}
	}
	return names
}

// settingName returns the setting a word names: its key, a table's entry
// such as style.labels.repository, or its environment variable, in any case and
// with or without UPKG_; "" for none.
func (a *app) settingName(word string) string {
	if k, ok := config.Lookup(word); ok && (!k.IsTable() || word != k.Name) {
		return word
	}
	upper := strings.ToUpper(word)
	for _, k := range config.Keys {
		if k.Env != "" && (upper == k.Env || "UPKG_"+upper == k.Env) {
			return k.Name
		}
	}
	return ""
}

// completeSettings completes config's arguments: the settings' keys, and
// the entries of tables that are set.
func (a *app) completeSettings(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	var names []string
	for _, k := range config.Keys {
		if !k.IsTable() {
			names = append(names, k.Name+"\t"+k.Env)
			continue
		}
		for key := range a.tableSettings(k.Name) {
			names = append(names, k.Name+"."+key)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// setting returns a setting's value and its source: the environment, the
// config file, shortened under the home directory, or the default. An
// empty value is the default, though it hides the files' values.
func (a *app) setting(name string) (value, source string) {
	value, set := a.settings.Lookup(name)
	if !set {
		return a.settingDefault(name), "default"
	}
	source = a.sources[name]
	if home := a.env["HOME"]; home != "" && strings.HasPrefix(source, home+"/") {
		source = "~" + source[len(home):]
	}
	if fallback := a.settingDefault(name); value == "" && fallback != "" {
		return fallback, source + ", empty"
	}
	return value, source
}

// settingDefault returns what upkg uses for a setting that is not set,
// here; "" for none, as for a table's entries, whose defaults are built in.
func (a *app) settingDefault(name string) string {
	if field, ok := strings.CutPrefix(name, "style.fields."); ok {
		for _, d := range ui.DefaultStyles() {
			if d.Key == field {
				return d.Spec.Encode()
			}
		}
		return color.Spec{}.Encode()
	}
	switch name {
	case "lists":
		return filepath.Join(a.configDir(), "upkg")
	case "host":
		return systemHostName()
	case "system":
		return system.Detect("", exec.LookPath)
	case "aur_helper":
		if a.system == "arch" {
			if b, ok := a.backend().(interface{ Helper() string }); ok {
				return b.Helper()
			}
		}
	case "columns.ls":
		return lsColumns
	case "columns.find":
		return searchColumns
	case "columns.info":
		return infoColumns
	case "repology.enabled":
		return "true"
	case "repology.repo":
		if slices.Contains(system.Systems, a.system) {
			return repology.Repo(a.system, a.system, "")
		}
	case "cache":
		return defaultCache
	}
	return ui.Defaults[name]
}

// writeConfig prints a config.toml of every setting a file may hold, each
// under what it sets: with current, what is set, from where, and the rest
// commented out at its default; else all of them so.
func (a *app) writeConfig(args []string, current bool) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	mode := defaultsMode
	if current {
		mode = currentMode
	}
	text := a.configTOML(mode)
	if _, err := a.ui.Out.Write([]byte(text)); err != nil {
		return a.done(err)
	}
	return a.badSetting
}

// configMode is what configTOML writes: the defaults, commented out, as
// config defaults does; the settings as they are, the rest commented out, as
// config current does; or the defaults set, as the docs show them.
type configMode int

const (
	defaultsMode configMode = iota
	currentMode
	setMode
)

// configTOML returns config defaults' or config current's text: a section
// per table, under a rule and what it holds, its settings beside a brief
// note, or, set, where from.
func (a *app) configTOML(mode configMode) string {
	current := mode == currentMode
	var b strings.Builder
	switch mode {
	case currentMode:
		b.WriteString("# upkg's settings as they are now: what is set, and where from, and the rest\n" +
			"# at its defaults, commented out. See upkg-config(5).\n")
	case defaultsMode:
		b.WriteString("# upkg's settings at their defaults: uncomment a line to change it.\n" +
			"# See upkg-config(5).\n")
	default:
		b.WriteString("# upkg's settings at their defaults. See upkg-config(5).\n")
	}
	var set []string
	for _, k := range config.Keys {
		if value, ok := a.settings.Lookup(k.Name); ok && k.EnvOnly && current {
			set = append(set, k.Env+"="+value)
		}
	}
	section := ""
	var lines []tomlLine
	begin := func(name string) {
		b.WriteString(alignLines(lines))
		lines = nil
		s := config.Sections[name]
		b.WriteString("\n" + rule(s.Title) + comment(s.Doc))
		if name == "" && len(set) > 0 {
			b.WriteString(comment("The environment sets: " + strings.Join(set, " ")))
		}
		if name != "" {
			fmt.Fprintf(&b, "[%s]\n", name)
		} else {
			b.WriteString("\n")
		}
		section = name
	}
	begin("")
	for _, k := range config.Keys {
		if k.EnvOnly {
			continue
		}
		if k.IsTable() {
			if k.Name != section {
				begin(k.Name)
			} else {
				b.WriteString(alignLines(lines) + "\n")
				lines = nil
			}
			kind := config.String
			if k.Kind == config.Styles {
				kind = config.Styles
			}
			for _, entry := range a.tableEntries(k.Name) {
				note := ""
				if k.Name == "style.icons" {
					note = iconNote(entry[0])
				}
				lines = append(lines, a.configLine(k.Name+"."+entry[0], entry[0], kind, entry[1], note, mode))
			}
			b.WriteString(alignLines(lines))
			lines = nil
			continue
		}
		name, table := k.Name, ""
		if dot := strings.LastIndex(k.Name, "."); dot > 0 {
			name, table = k.Name[dot+1:], k.Name[:dot]
		}
		if table != section {
			begin(table)
		}
		lines = append(lines, a.configLine(k.Name, name, k.Kind, a.settingDefault(k.Name), k.Doc, mode))
	}
	return b.String() + alignLines(lines)
}

// iconNote returns an icon's note: every set's icon for its key.
func iconNote(key string) string {
	var notes []string
	for _, set := range []string{"emoji", "nerd", "unicode"} {
		icon := ui.IconSets[set][key]
		if icon == "" {
			continue
		}
		notes = append(notes, set+" "+icon)
	}
	return strings.Join(notes, "  ")
}

// rule returns a section's rule: its title between equals signs, to 80
// columns.
func rule(title string) string {
	line := "# ==== " + title + " "
	return line + strings.Repeat("=", max(4, 80-len(line))) + "\n"
}

// tomlLine is a setting's line: commented out or not, its key, value, and
// note.
type tomlLine struct {
	commented        bool
	key, value, note string
}

// alignLines writes lines with their keys, equals signs, and notes in
// columns; a line too long for its note's column has its note above it.
// The defaults, commented out, set the column, so that a value set, such
// as a path, moves no other note; a setting's source follows its value.
func alignLines(lines []tomlLine) string {
	keys, column := 0, 0
	for _, l := range lines {
		keys = max(keys, len(l.key))
	}
	text := make([]string, len(lines))
	for i, l := range lines {
		text[i] = fmt.Sprintf("%-*s = %s", keys, l.key, l.value)
		if l.commented {
			text[i] = "# " + text[i]
		}
		if l.commented && l.note != "" && output.Width(text[i]) <= 44 {
			column = max(column, output.Width(text[i]))
		}
	}
	var b strings.Builder
	for i, l := range lines {
		switch {
		case l.note == "":
			b.WriteString(text[i])
		case !l.commented:
			b.WriteString(text[i] + "  # " + l.note)
		case output.Width(text[i]) > column:
			b.WriteString("# " + l.note + ":\n" + text[i])
		default:
			b.WriteString(text[i] + strings.Repeat(" ", column+2-output.Width(text[i])) + "# " + l.note)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// comment returns text as TOML comment lines, wrapped at 80 columns; a
// line break starts a paragraph, after an empty comment line; a line
// indented by two spaces is an example, kept as it is, under the one before.
func comment(text string) string {
	var b strings.Builder
	for i, paragraph := range strings.Split(text, "\n") {
		if strings.HasPrefix(paragraph, "  ") {
			b.WriteString("#" + paragraph + "\n")
			continue
		}
		if i > 0 {
			b.WriteString("#\n")
		}
		line := "#"
		for _, word := range strings.Fields(paragraph) {
			if len(line)+1+len(word) > 80 && line != "#" {
				b.WriteString(line + "\n")
				line = "#"
			}
			line += " " + word
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// tableEntries returns a table's entries to write: the built-in ones, then
// those the settings add, each with its default.
func (a *app) tableEntries(table string) [][2]string {
	var entries [][2]string
	switch table {
	case "style.labels":
		entries = ui.DefaultLabels()
	case "style.roles":
		// The dark theme's, as an example: the one in use depends on the
		// terminal's background.
		if t, _ := theme.Load("dark", nil); t != nil {
			for _, role := range theme.Roles {
				entries = append(entries, [2]string{role, t.Specs[role].Encode()})
			}
		}
	case "style.fields":
		for _, d := range ui.DefaultStyles() {
			entries = append(entries, [2]string{d.Key, d.Spec.Encode()})
		}
	case "style.icons":
		// Every key, with the default set's icon; "" where it has none.
		for _, key := range ui.IconKeys {
			entries = append(entries, [2]string{key, ui.IconSets[ui.Defaults["style.icons.set"]][key]})
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		seen[e[0]] = true
	}
	var added []string
	for key := range a.tableSettings(table) {
		if !seen[key] {
			added = append(added, key)
		}
	}
	sort.Strings(added)
	for _, key := range added {
		entries = append(entries, [2]string{key, ""})
	}
	return entries
}

// configLine returns a setting's line: with current and the setting set,
// its value, noting where from; else its default, commented out, noting
// what it is.
func (a *app) configLine(full, key string, kind config.Kind, fallback, note string, mode configMode) tomlLine {
	if mode == currentMode {
		if value, ok := a.settings.Lookup(full); ok && value != "" {
			source := a.sources[full]
			if home := a.env["HOME"]; home != "" && strings.HasPrefix(source, home+"/") {
				source = "~" + source[len(home):]
			}
			return tomlLine{key: key, value: tomlValue(kind, value), note: source}
		}
	}
	return tomlLine{commented: mode != setMode, key: key, value: tomlValue(kind, fallback), note: note}
}

// tomlValue writes a setting's value as TOML: a number or a boolean as it
// is, a list as an array of strings, a style as a table, else a string.
func tomlValue(kind config.Kind, value string) string {
	switch kind {
	case config.Styles:
		return tomlStyle(value)
	case config.Int, config.Bool:
		if value != "" {
			return value
		}
	case config.List:
		var items []string
		for _, item := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' }) {
			items = append(items, tomlString(item))
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return tomlString(value)
}

// tomlStyle writes an encoded style as an inline table, { fg = "magenta",
// bold = true }; {} for none.
func tomlStyle(text string) string {
	spec, _ := color.DecodeText(text)
	var parts []string
	if spec.Foreground != "" {
		parts = append(parts, "fg = "+tomlString(spec.Foreground))
	}
	if spec.Background != "" {
		parts = append(parts, "bg = "+tomlString(spec.Background))
	}
	for _, attribute := range []struct {
		on   bool
		name string
	}{{spec.Bold, "bold"}, {spec.Dim, "dim"}, {spec.Italic, "italic"}, {spec.Underline, "underline"}} {
		if attribute.on {
			parts = append(parts, attribute.name+" = true")
		}
	}
	if len(parts) == 0 {
		return "{}"
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// tomlString quotes a TOML basic string.
func tomlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`).Replace(s) + `"`
}

// editConfig opens the user's config.toml in the editor, making it from the
// defaults when there is none, then checks it.
func (a *app) editConfig(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	file := config.UserFile(a.environ)
	editor := strings.Fields(a.env["VISUAL"])
	if len(editor) == 0 {
		editor = strings.Fields(a.env["EDITOR"])
	}
	if len(editor) == 0 {
		editor = []string{"vi"}
	}
	command := append(editor, file)
	if a.opts.dryRun {
		a.runner.Run(command...)
		return exitOK
	}
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return a.done(err)
		}
		if err := os.WriteFile(file, []byte(a.configTOML(defaultsMode)), 0o644); err != nil {
			return a.done(err)
		}
		a.ui.Info("Made %s from the defaults.", file)
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		a.ui.Error("%s failed: %v", command[0], err)
		return exitFailed
	}
	_, _, problems := config.Load(nil, file)
	for _, problem := range problems {
		a.ui.Error("%v", problem)
	}
	if len(problems) > 0 {
		return exitUsage
	}
	return exitOK
}

// showTerminal prints what upkg finds of the terminal.
func (a *app) showTerminal(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	f := a.ui.Terminal
	yes := map[bool]string{true: "yes", false: "no"}
	// What human output on this terminal uses: the setting, capped.
	used := f.Depth
	if name := a.settings.Or("style.color", ui.Auto); name != ui.Auto {
		if depth, ok := color.Depths[name]; ok {
			used = min(depth, f.Max)
		}
	}
	u := a.ui
	if u.Theme == nil {
		u = &ui.UI{}
		u.SetTheme(a.settings, a.environ, ui.RealTerminal.IsTerminal(os.Stdin), ui.RealTerminal.Background)
	}
	where := "built in"
	if u.Theme.File != "" {
		where = u.Theme.File
	}
	rows := [][]string{
		{"term", f.Term},
		{"colorterm", f.ColorTerm},
		{"program", f.Program},
		{"colors", f.Depth.String() + " (" + f.Why + ")"},
		{"most colors", f.Max.String()},
		{"colors used", used.String()},
		{"utf-8", yes[f.UTF8]},
		{"background", strings.TrimSpace(u.Background + " (" + u.BackgroundWhy + ")")},
		{"theme", u.Theme.Name + " (" + where + ")"},
		{"icons", iconsUsed(a.settings, f)},
		{"icon widths", iconWidths(a.settings, f, u.IconWidths)},
	}
	if u.Background == "" {
		rows[len(rows)-2][1] = "not asked: style.theme names one"
	}
	return a.done(a.render(output.Table{Fields: []string{"fact", "value"}, Rows: rows}, false, a.columnsFor("", "")))
}

// iconsUsed returns the icon set human output uses, and why.
func iconsUsed(s config.Settings, f term.Facts) string {
	set, why := ui.IconSet(s, f)
	return set + " (" + why + ")"
}

// iconWidths returns how the terminal's widths for the icon set's icons
// compare with Unicode's, by which upkg would count them: measured now,
// where setup did not, on /dev/tty, with stdin a terminal.
func iconWidths(s config.Settings, f term.Facts, widths map[string]int) string {
	set, _ := ui.IconSet(s, f)
	if set == "off" {
		return "none: no icons"
	}
	if widths == nil && !ui.RealTerminal.IsTerminal(os.Stdin) {
		return "not measured: stdin is not a terminal"
	}
	if widths == nil {
		var texts []string
		for _, icon := range ui.IconSets[set] {
			texts = append(texts, icon)
		}
		sort.Strings(texts)
		if widths = term.MeasureWidths(slices.Compact(texts)); widths == nil {
			return "not measured: the terminal did not answer"
		}
	}
	var differ []string
	for icon, width := range widths {
		if unicode := output.UnicodeWidth(icon); width != unicode {
			differ = append(differ, fmt.Sprintf("%s %d, not %d", icon, width, unicode))
		}
	}
	if len(differ) == 0 {
		return "as Unicode says"
	}
	sort.Strings(differ)
	return "measured: " + strings.Join(differ, "; ")
}

// showTheme prints a theme's file: NAME's, else the one in use.
func (a *app) showTheme(args []string) int {
	if len(args) > 1 {
		return a.usage("%s takes a theme's name, or none.", a.name())
	}
	u := a.ui
	if u.Theme == nil || len(args) == 1 {
		u = &ui.UI{}
		s := a.settings
		if len(args) == 1 {
			s = config.Settings{"style.theme": args[0]}
		}
		u.SetTheme(s, a.environ, ui.RealTerminal.IsTerminal(os.Stdin), ui.RealTerminal.Background)
		if len(u.Warnings) > 0 && (len(args) == 1 && u.Theme.Name != args[0]) {
			for _, w := range u.Warnings {
				a.ui.Error("%s", w)
			}
			return exitFailed
		}
	}
	_, err := a.ui.Out.Write([]byte(u.Theme.Text))
	return a.done(err)
}
