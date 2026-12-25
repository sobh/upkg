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
)

// Kind is a setting's TOML type.
type Kind int

const (
	String Kind = iota
	Int
	Bool
	List   // an array of strings; in the environment, separated by commas
	Table  // a table of strings, its keys free, such as style.labels
	Styles // a table of styles: as words, or tables of fg, bg, bold, …
)

// Key is a setting: its name in config.toml, dotted under its table, its
// environment variable, "" for none, its kind, and what it sets, which
// config defaults and current write above it. EnvOnly settings are the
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
		Doc: "Act for another system: arch, void, debian, fedora, or openbsd."},
	{Name: "host", Env: "UPKG_HOST", Kind: String, EnvOnly: true,
		Doc: "This host's name in hosts/."},
	{Name: "lists", Env: "UPKG_LISTS", Kind: String, EnvOnly: true,
		Doc: "The directory of hosts/, lists/, and packages.map."},
	{Name: "aur_helper", Env: "UPKG_AUR_HELPER", Kind: String,
		Doc: "The AUR helper on Arch: yay or paru; by default the first installed."},
	{Name: "cache", Env: "UPKG_CACHE", Kind: String,
		Doc: "The cache, which holds the package index."},
	{Name: "output", Env: "UPKG_OUTPUT", Kind: String,
		Doc: "The output format: human, text, json, or auto (human on a terminal, else text)."},
	{Name: "table", Env: "UPKG_TABLE", Kind: String,
		Doc: "The tables' style: box or plain."},
	{Name: "footer", Env: "UPKG_FOOTER", Kind: Int,
		Doc: "Repeat the header at the bottom of tables with more rows than this."},
	{Name: "links", Env: "UPKG_LINKS", Kind: String,
		Doc: "Terminal hyperlinks: auto (none on the Linux console) or off."},
	{Name: "search_order", Env: "UPKG_SEARCH_ORDER", Kind: String,
		Doc: "Where find puts the best matches: first or last, just above the prompt."},
	{Name: "columns.ls", Env: "UPKG_LS_COLUMNS", Kind: List,
		Doc: "ls's human columns."},
	{Name: "columns.find", Env: "UPKG_FIND_COLUMNS", Kind: List,
		Doc: "find's human columns."},
	{Name: "repology.enabled", Env: "UPKG_REPOLOGY", Kind: Bool,
		Doc: "Whether upkg asks Repology for names neither packages.map nor this system knows."},
	{Name: "repology.repo", Env: "UPKG_REPOLOGY_REPO", Kind: String, EnvOnly: true,
		Doc: "Repology's repository for this system, such as debian_13."},
	{Name: "style.color", Env: "UPKG_COLOR", Kind: String,
		Doc: "The colors: auto (the terminal's), truecolor, 256, 16, or off; never more than the terminal shows."},
	{Name: "style.labels", Kind: Table,
		Doc: "The human headers' labels, by field."},
	{Name: "style.fields", Kind: Styles,
		Doc: "The human output's styles, by field, or field.value: a table of fg and bg, colors such as red, bright-blue, color208, or #c678dd, and bold, dim, italic, and underline; or its words, \"bold #c678dd\". header is the headers', zebra the shaded rows'."},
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
			case known && setting.Kind == Styles && isTable && key != setting.Name && styleKeys(sub):
				if words, err := styleWords(sub); err != nil {
					bad(key, fmt.Sprintf("%s: %v", key, err))
				} else {
					set(key, words)
				}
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

// styleAttributes are a style table's boolean keys, in the order its words
// are written.
var styleAttributes = []string{"bold", "dim", "italic", "underline"}

// styleKeys reports a table that is a style: its keys all fg, bg, or an
// attribute. Another table holds fields, as action holds drift.
func styleKeys(table map[string]any) bool {
	for key := range table {
		if key != "fg" && key != "bg" && !slices.Contains(styleAttributes, key) {
			return false
		}
	}
	return len(table) > 0
}

// styleWords writes a style table as a style's words: { fg = "red", bold =
// true } as "bold red".
func styleWords(table map[string]any) (string, error) {
	var words []string
	for _, attribute := range styleAttributes {
		if value, ok := table[attribute]; ok {
			on, isBool := value.(bool)
			if !isBool {
				return "", fmt.Errorf("%s: not true or false: %v", attribute, value)
			}
			if on {
				words = append(words, attribute)
			}
		}
	}
	for _, place := range []string{"fg", "bg"} {
		if value, ok := table[place]; ok {
			c, isString := value.(string)
			if !isString || strings.ContainsAny(c, " \t") || c == "" {
				return "", fmt.Errorf("%s: not a color: %v", place, value)
			}
			if place == "bg" {
				words = append(words, "bg")
			}
			words = append(words, c)
		}
	}
	return strings.Join(words, " "), nil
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
