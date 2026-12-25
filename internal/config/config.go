// Package config reads upkg's settings: the environment, the user's
// config.toml, and the system's, in that order of precedence, merged key by
// key.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/sobh/upkg/internal/color"
)

// Kind is a setting's TOML type.
type Kind int

const (
	String Kind = iota
	Int
	Bool
	List   // an array of strings; in the environment, separated by commas
	Table  // a table of strings, its keys free, such as style.labels
	Styles // a table of styles, each a table of fg, bg, bold, …, kept encoded
)

// Key is a setting: its name in config.toml, dotted under its table, its
// environment variable, "" for none, its kind, and what it sets, briefly,
// which config defaults and current write beside it. EnvOnly settings are the
// machine's, which a config file shared across machines must not set, or
// for a run, such as lists for tests and previews.
type Key struct {
	Name, Env string
	Kind      Kind
	EnvOnly   bool
	Doc       string
}

// Keys are the settings, in the order config prints them.
var Keys = []Key{
	{Name: "system", Env: "UPKG_SYSTEM", Kind: String, EnvOnly: true,
		Doc: "act for another system: arch, void, debian, fedora, or openbsd"},
	{Name: "host", Env: "UPKG_HOST", Kind: String, EnvOnly: true,
		Doc: "this host's name in hosts/"},
	{Name: "lists", Env: "UPKG_LISTS", Kind: String, EnvOnly: true,
		Doc: "the directory of hosts/, lists/, and packages.map"},
	{Name: "aur_helper", Env: "UPKG_AUR_HELPER", Kind: String,
		Doc: "yay or paru; else the first installed"},
	{Name: "cache", Env: "UPKG_CACHE", Kind: String,
		Doc: "holds the package index"},
	{Name: "output", Env: "UPKG_OUTPUT", Kind: String,
		Doc: "human, text, json, or auto"},
	{Name: "table", Env: "UPKG_TABLE", Kind: String,
		Doc: "box or plain"},
	{Name: "footer", Env: "UPKG_FOOTER", Kind: Int,
		Doc: "the header again under tables of more rows"},
	{Name: "links", Env: "UPKG_LINKS", Kind: String,
		Doc: "terminal hyperlinks: auto or off"},
	{Name: "search_order", Env: "UPKG_SEARCH_ORDER", Kind: String,
		Doc: "best matches first, or last by the prompt"},
	{Name: "columns.ls", Env: "UPKG_LS_COLUMNS", Kind: List,
		Doc: ""},
	{Name: "columns.find", Env: "UPKG_FIND_COLUMNS", Kind: List,
		Doc: ""},
	{Name: "columns.info", Env: "UPKG_INFO_COLUMNS", Kind: List,
		Doc: "after the name, which titles each"},
	{Name: "repology.enabled", Env: "UPKG_REPOLOGY", Kind: Bool,
		Doc: "ask Repology names no one here knows"},
	{Name: "repology.repo", Env: "UPKG_REPOLOGY_REPO", Kind: String, EnvOnly: true,
		Doc: "Repology's repository for this system, such as debian_13"},
	{Name: "style.color", Env: "UPKG_COLOR", Kind: String,
		Doc: "auto, truecolor, 256, 16, mono, or off"},
	{Name: "style.theme", Env: "UPKG_THEME", Kind: String,
		Doc: "auto, or a theme's name"},
	{Name: "style.dark", Kind: String,
		Doc: "auto's on a dark background"},
	{Name: "style.light", Kind: String,
		Doc: "and on a light one"},
	{Name: "style.heatmap", Env: "UPKG_HEATMAP", Kind: List,
		Doc: "colored by their place; off for none"},
	{Name: "style.icons.show", Env: "UPKG_ICONS", Kind: String,
		Doc: "auto (where the terminal can) or off"},
	{Name: "style.icons.set", Env: "UPKG_ICON_SET", Kind: String,
		Doc: "emoji, unicode, nerd, or auto"},
	{Name: "style.icons.nerd", Kind: String,
		Doc: "wide (a space after each icon) or narrow (Mono fonts)"},
	{Name: "style.icons.info", Kind: Bool,
		Doc: "header icons beside info's field names"},
	{Name: "style.icons.alone", Kind: List,
		Doc: "columns whose icons stand for their words; off for none"},
	{Name: "style.icons", Kind: Table,
		Doc: "by field.value or field; \"\" for none"},
	{Name: "style.labels", Kind: Table,
		Doc: "by field"},
	{Name: "style.roles", Kind: Styles,
		Doc: "by role"},
	{Name: "style.fields", Kind: Styles,
		Doc: "by field, or field.value"},
}

// Section is a part of config.toml: a table, or "" for the top, with its
// title and what it holds, which config defaults and current write above
// its settings.
type Section struct{ Title, Doc string }

// Sections are config.toml's parts, by table.
var Sections = map[string]Section{
	"": {"General", "How upkg prints, and where it keeps its index.\n" +
		"output is human tables on a terminal and tab-separated text when piped, by default; json " +
		"is for scripts. table and footer shape human tables, and links makes names, versions, and " +
		"origins open their pages where the terminal shows hyperlinks.\n" +
		"system, host, lists, and repology.repo are this machine's, found on it: set them in the " +
		"environment only, never in a file your machines share, as UPKG_HOST=laptop upkg apply -n."},
	"columns": {"Columns", "The columns of human tables, left to right; text and json keep every " +
		"field. A column may be any field the command has: name, version, repository, origin, " +
		"installed (find), explicit (ls), size, rank, worth, description, outdated, and the " +
		"popularity fields, arch_installs, debian_installs, aur_votes, and aur_popularity.\n" +
		"-c picks them for one run, as upkg ls -c name,size. info's list orders its fields under " +
		"the name, which titles each package."},
	"repology": {"Repology", "Repology knows each project's package names on every system. upkg " +
		"asks it only for names neither packages.map nor this system knows, a request a second, " +
		"and keeps the answers a week.\n" +
		"enabled = false keeps upkg offline: a name then resolves only where packages.map has it, " +
		"or this system has a package of that name; apply lists the others as problems."},
	"style": {"Style", "How human output looks; text and json have no style.\n" +
		"color is how many colors to use, never more than the terminal shows: auto finds it from " +
		"TERM and COLORTERM; mono keeps bold, dim, italic, and underline without colors, as " +
		"NO_COLOR does; off writes no styles. A color the terminal cannot show becomes the nearest " +
		"it can.\n" +
		"theme names the colors: auto picks dark or light by the terminal's background, which upkg " +
		"asks the terminal. upkg config theme dark prints a theme to start your own from, in " +
		"~/.config/upkg/themes/.\n" +
		"heatmap colors size, rank, worth, and popularity by their place among the table's values, " +
		"from the theme's heat-low to heat-high: big sizes hot, and high rank, worth, and " +
		"popularity cool."},
	"style.icons": {"Icons", "Icons go beside the words.\n" +
		"show is whether: auto shows them where the terminal can, with UTF-8 and not on the Linux " +
		"console, else the words alone; off, never.\n" +
		"set is which: emoji, the default; unicode, symbols every font has; nerd, Nerd Font " +
		"glyphs, the systems' logos among them; or auto, nerd on terminals with Nerd Font symbols, " +
		"else unicode.\n" +
		"nerd is how your font draws Nerd Font icons, which upkg cannot tell: wide, over the next " +
		"column, so upkg puts a space after each; or narrow, within one, as Symbols Nerd Font Mono " +
		"does.\n" +
		"alone lists the columns whose cells, and header, show the icon without the word: ✅ for " +
		"installed, 🗼 for the system's own packages. info keeps the words; info = true puts header " +
		"icons beside its field names.\n" +
		"Single icons change the set's, by field.value or field, and \"\" drops one, as " +
		"action.install = \"🚀\"; header.FIELD is a column's header icon. The notes beside them " +
		"give every set's icon."},
	"style.labels": {"Labels", "The headers' labels, by field, over the built-in ones, as " +
		"repository = \"REPOSITORY\". A column whose header is its icon shows its label where " +
		"icons are off."},
	"style.roles": {"Roles", "The theme's roles, over its own: the styles the fields take, so " +
		"that one line restyles every field of a role, as warn = { fg = \"#ff8800\", bold = true } " +
		"does drift and flags. A role is a table, as a field's style is, and may name the theme's " +
		"palette and its other roles. The values below are the dark theme's; upkg config theme " +
		"prints the one in use. A theme of your own, in ~/.config/upkg/themes/, changes them for " +
		"every machine that picks it; this table, for those that read this file."},
	"style.fields": {"Field styles", "Styles, by field, or field.value, over the theme's: a table " +
		"of fg and bg, and bold, dim, italic, and underline; {} for none, the terminal's own color.\n" +
		"A color is one of the terminal's 16, black, red, green, yellow, blue, magenta, cyan, and " +
		"white, each with a bright- one, and gray; color16 to color255 of the 256-color palette; " +
		"#rrggbb or #rgb; or a name the theme gives.\n" +
		"The theme's roles are accent (names, totals), value (versions, sizes), info " +
		"(repositories, origins), note (licenses, votes), good (installs, ranks, what apply adds), " +
		"warn (drift, flags), bad (removals, failures), muted (dependencies), link (urls), header, " +
		"key (info's field names), zebra (the shaded rows), and heat-low and heat-high (the " +
		"heatmaps' ends). A role is a whole style, so { fg = \"warn\" } is the theme's warn, bold " +
		"or not as the theme has it. The defaults are in roles, so a theme changes them all. A " +
		"theme of your own may name colors in a palette too, such as frost; upkg config theme " +
		"prints the theme in use. For example:\n" +
		"  name          = { fg = \"#c678dd\", bold = true }    # 24-bit, bold\n" +
		"  version       = { fg = \"bright-cyan\" }             # one of the 16\n" +
		"  size          = { fg = \"color208\" }                # 256-color palette\n" +
		"  action.drift  = { fg = \"warn\", underline = true }  # warn role, underlined\n" +
		"  action.remove = { fg = \"white\", bg = \"red\" }       # white on red\n" +
		"  license       = { italic = true }                  # italic, no color\n" +
		"  description   = { dim = true }                     # dim\n" +
		"  zebra         = {}                                 # no shaded rows\n" +
		"  icon.origin.community = { fg = \"bad\" }  # 👥 red, in nerd and unicode\n" +
		"header is the headers' style, key info's field names', zebra the shaded rows', and " +
		"icon.KEY an icon's, apart from its cell, as style.icons names them. A field set here keeps " +
		"its style over its heatmap: size above has no heatmap."},
}

// IsTable reports a table of entries, whose keys are free: Table or Styles.
func (k Key) IsTable() bool { return k.Kind == Table || k.Kind == Styles }

// Lookup returns the setting a name is, or the table a dotted name is in.
func Lookup(name string) (Key, bool) {
	for _, k := range Keys {
		if k.Name == name || k.IsTable() && strings.HasPrefix(name, k.Name+".") {
			return k, true
		}
	}
	return Key{}, false
}

// SystemFile is the system-wide config file.
const SystemFile = "/etc/upkg/config.toml"

// Environment is the source of a setting the environment sets.
const Environment = "environment"

// Settings holds the settings that are set, by name, empty values included;
// a table's entries as TABLE.KEY, a list's items joined by commas, a
// number and a boolean as text: true or false.
type Settings map[string]string

// Get returns a setting's value, or "" when it is not set.
func (s Settings) Get(key string) string { return s[key] }

// Lookup returns a setting's value and whether it is set.
func (s Settings) Lookup(key string) (string, bool) {
	value, ok := s[key]
	return value, ok
}

// Or returns a setting's value, or fallback when it is not set or empty.
func (s Settings) Or(key, fallback string) string {
	if value := s[key]; value != "" {
		return value
	}
	return fallback
}

// Enabled reports whether a boolean setting is on: unless it is false.
func (s Settings) Enabled(key string) bool { return s[key] != "false" }

// Table returns a table's entries, by their keys in it.
func (s Settings) Table(name string) map[string]string {
	entries := map[string]string{}
	for key, value := range s {
		if rest, ok := strings.CutPrefix(key, name+"."); ok {
			entries[rest] = value
		}
	}
	return entries
}

// Sources are where each setting that is set comes from: Environment, or
// a config file's name.
type Sources map[string]string

// Problem is a setting upkg cannot use: in a file, at a line when known,
// or in the environment.
type Problem struct {
	File string
	Line int
	Text string
}

func (p Problem) Error() string {
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s", p.File, p.Text)
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Text)
}

// UserFile returns the user's config file: under XDG_CONFIG_HOME when it is
// set, else under ~/.config.
func UserFile(environ []string) string {
	env := toMap(environ)
	if base := env["XDG_CONFIG_HOME"]; base != "" {
		return filepath.Join(base, "upkg", "config.toml")
	}
	return filepath.Join(env["HOME"], ".config", "upkg", "config.toml")
}

// Load reads the settings: the environment's first, then the files', each
// only where nothing before set the key, a table's entries each; and where
// each comes from. A file that is missing is skipped; what upkg cannot
// use comes back as problems.
func Load(environ []string, files ...string) (Settings, Sources, []Problem) {
	settings, sources := Settings{}, Sources{}
	env := toMap(environ)
	var problems []Problem
	for _, k := range Keys {
		value, ok := env[k.Env]
		if k.Env == "" || !ok {
			continue
		}
		switch k.Kind {
		case Bool:
			b, valid := parseBool(value)
			if !valid {
				problems = append(problems, Problem{File: Environment, Text: fmt.Sprintf("%s: not on or off: %s", k.Env, value)})
				continue
			}
			value = b
		case List:
			value = strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' }), ",")
		}
		settings[k.Name], sources[k.Name] = value, Environment
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, Problem{File: name, Text: err.Error()})
			continue
		}
		problems = append(problems, parse(name, string(data), settings, sources)...)
	}
	return settings, sources, problems
}

// parseBool reads an environment variable's boolean: on, true, yes, or 1,
// and off, false, no, or 0; empty stays empty, the default.
func parseBool(value string) (string, bool) {
	switch strings.ToLower(value) {
	case "on", "true", "yes", "1":
		return "true", true
	case "off", "false", "no", "0":
		return "false", true
	case "":
		return "", true
	}
	return "", false
}

// parse adds a file's settings that nothing before it set.
func parse(name, text string, settings Settings, sources Sources) []Problem {
	var data map[string]any
	if _, err := toml.Decode(text, &data); err != nil {
		var perr toml.ParseError
		if errors.As(err, &perr) {
			return []Problem{{name, perr.Position.Line, perr.Message}}
		}
		return []Problem{{File: name, Text: err.Error()}}
	}
	lines := keyLines(text)
	var problems []Problem
	set := func(key, value string) {
		if _, done := settings[key]; !done {
			settings[key], sources[key] = value, name
		}
	}
	bad := func(key, text string) {
		problems = append(problems, Problem{name, lines[key], text})
	}
	var walk func(prefix string, table map[string]any)
	walk = func(prefix string, table map[string]any) {
		names := make([]string, 0, len(table))
		for k := range table {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			key, value := prefix+k, table[k]
			setting, known := Lookup(key)
			sub, isTable := value.(map[string]any)
			switch {
			case known && setting.Kind == Styles && isTable && key != setting.Name && color.IsSpec(sub):
				if spec, err := color.Decode(sub); err != nil {
					bad(key, fmt.Sprintf("%s: %v", key, err))
				} else {
					set(key, spec.Encode())
				}
			case known && setting.Kind == Styles && !isTable:
				bad(key, fmt.Sprintf("%s: not a style table, such as { fg = \"red\", bold = true }: %v", key, value))
			case known && setting.IsTable():
				if isTable {
					walk(key+".", sub)
				} else if s, ok := value.(string); ok && key != setting.Name {
					set(key, s)
				} else {
					bad(key, fmt.Sprintf("%s: not a string: %v", key, value))
				}
			case known && setting.EnvOnly:
				bad(key, fmt.Sprintf("%s is this machine's: set %s in the environment", key, setting.Env))
			case known:
				if text, ok := convert(setting.Kind, value); ok {
					set(key, text)
				} else {
					bad(key, fmt.Sprintf("%s: not %s: %v", key, kindName(setting.Kind), value))
				}
			case isTable && hasKeysUnder(key):
				walk(key+".", sub)
			default:
				bad(key, "unknown setting: "+key)
			}
		}
	}
	walk("", data)
	return problems
}

// convert writes a TOML value of a kind as text, reporting whether it is
// of that kind.
func convert(kind Kind, value any) (string, bool) {
	switch kind {
	case String:
		s, ok := value.(string)
		return s, ok
	case Int:
		n, ok := value.(int64)
		return strconv.FormatInt(n, 10), ok
	case Bool:
		b, ok := value.(bool)
		return strconv.FormatBool(b), ok
	case List:
		items, ok := value.([]any)
		if !ok {
			return "", false
		}
		texts := make([]string, len(items))
		for i, item := range items {
			if texts[i], ok = item.(string); !ok {
				return "", false
			}
		}
		return strings.Join(texts, ","), true
	}
	return "", false
}

func kindName(kind Kind) string {
	return [...]string{"a string", "a number", "true or false", "a list of strings", "a table", "a table"}[kind]
}

// hasKeysUnder reports whether settings are named under a table, such as
// columns for columns.ls.
func hasKeysUnder(table string) bool {
	return slices.ContainsFunc(Keys, func(k Key) bool { return strings.HasPrefix(k.Name, table+".") })
}

// keyLines returns the line of each key in a TOML file, by its full dotted
// name, for the problems; it reads tables' headers and key = value lines,
// and misses keys it cannot tell, which are reported without a line.
func keyLines(text string) map[string]int {
	lines := map[string]int{}
	table := ""
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "[["):
			continue
		case strings.HasPrefix(line, "["):
			if end := strings.Index(line, "]"); end > 0 {
				table = unquoteKey(line[1:end]) + "."
				lines[strings.TrimSuffix(table, ".")] = n + 1
			}
		default:
			if key, _, found := strings.Cut(line, "="); found && !strings.HasPrefix(line, "#") {
				name := table + unquoteKey(key)
				if _, seen := lines[name]; !seen {
					lines[name] = n + 1
				}
			}
		}
	}
	return lines
}

// unquoteKey trims a dotted key's parts and their quotes.
func unquoteKey(key string) string {
	parts := strings.Split(key, ".")
	for i, part := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(part), `"'`)
	}
	return strings.Join(parts, ".")
}

func toMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		if key, value, found := strings.Cut(entry, "="); found {
			env[key] = value
		}
	}
	return env
}
