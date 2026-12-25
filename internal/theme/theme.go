// Package theme reads themes: TOML files of a palette, named colors, and
// roles, the styles fields take, such as accent or warn. A theme may
// extend another, taking its palette and roles; else it extends the
// built-in theme of its background, so that every role has a style.
package theme

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/sobh/upkg/internal/color"
)

//go:embed themes/*.toml
var builtin embed.FS

// Builtin are the built-in themes' names.
var Builtin = []string{"dark", "light"}

// Roles are the roles upkg's fields take; a theme may add its own.
var Roles = []string{"accent", "value", "info", "note", "good", "warn", "bad", "muted",
	"link", "header", "key", "zebra", "heat-low", "heat-high"}

// Theme is a read theme.
type Theme struct {
	Name       string
	File       string // its file, or "" for a built-in theme
	Text       string // its file's text
	Background string // dark or light
	Names      color.Names
	Specs      map[string]color.Spec // its roles as written, its base's too
	Icons      map[string]string     // over the icon set's, by field.value or field
}

// file is a theme file's keys.
type file struct {
	Background string
	Extends    string
	Palette    map[string]string
	Roles      map[string]any
	Icons      map[string]string
}

var themeName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// Load reads the theme of a name, from the first of dirs that has
// NAME.toml, else built in. The problems in a theme it reads do not stop
// it: a bad color or role keeps its base's.
func Load(name string, dirs []string) (*Theme, []error) {
	return load(name, dirs, 0)
}

func load(name string, dirs []string, depth int) (*Theme, []error) {
	if !themeName.MatchString(name) {
		return nil, []error{fmt.Errorf("no theme %q: a name is letters, digits, and . _ -", name)}
	}
	if depth > 4 {
		return nil, []error{fmt.Errorf("theme %s: extends too deep, or itself", name)}
	}
	t := &Theme{Name: name}
	for _, dir := range dirs {
		path := filepath.Join(dir, name+".toml")
		if data, err := os.ReadFile(path); err == nil {
			t.File, t.Text = path, string(data)
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, []error{err}
		}
	}
	if t.File == "" {
		data, err := builtin.ReadFile("themes/" + name + ".toml")
		if err != nil {
			return nil, []error{fmt.Errorf("no theme %s: not in %s, nor built in (%s)",
				name, strings.Join(dirs, " or "), strings.Join(Builtin, ", "))}
		}
		t.Text = string(data)
	}
	where := t.File
	if where == "" {
		where = "built-in theme " + name
	}
	var f file
	md, err := toml.Decode(t.Text, &f)
	if err != nil {
		return nil, []error{fmt.Errorf("%s: %v", where, err)}
	}
	var problems []error
	for _, key := range md.Undecoded() {
		// A role's table is read below, as a style.
		if len(key) > 2 && key[0] == "roles" {
			continue
		}
		problems = append(problems, fmt.Errorf("%s: unknown key: %s", where, key))
	}

	// The base: what it extends, else the built-in theme of its background.
	base := f.Extends
	if base == "" && t.File == "" && contains(Builtin, name) {
		base = ""
	} else if base == "" {
		base = "dark"
		if f.Background == "light" {
			base = "light"
		}
	}
	t.Names = color.Names{Colors: map[string]color.Color{}, Styles: map[string]color.Style{}}
	t.Icons = map[string]string{}
	t.Specs = map[string]color.Spec{}
	t.Background = f.Background
	if base != "" {
		parent, errs := load(base, dirs, depth+1)
		problems = append(problems, errs...)
		if parent != nil {
			maps.Copy(t.Names.Colors, parent.Names.Colors)
			maps.Copy(t.Names.Styles, parent.Names.Styles)
			maps.Copy(t.Icons, parent.Icons)
			maps.Copy(t.Specs, parent.Specs)
			if t.Background == "" {
				t.Background = parent.Background
			}
		}
	}
	switch t.Background {
	case "":
		t.Background = "dark"
	case "dark", "light":
	default:
		problems = append(problems, fmt.Errorf("%s: background: dark or light, not %s", where, t.Background))
		t.Background = "dark"
	}
	for _, key := range sorted(f.Palette) {
		c, ok := color.ParseColor(f.Palette[key])
		if !ok {
			problems = append(problems, fmt.Errorf("%s: palette.%s: not a color: %s", where, key, f.Palette[key]))
			continue
		}
		t.Names.Colors[key] = c
	}
	maps.Copy(t.Icons, f.Icons)
	// Roles may name the palette's colors and the base's roles.
	baseRoles := maps.Clone(t.Names.Styles)
	for _, key := range sorted(f.Roles) {
		table, ok := f.Roles[key].(map[string]any)
		if !ok {
			problems = append(problems, fmt.Errorf("%s: roles.%s: not a style table: %v", where, key, f.Roles[key]))
			continue
		}
		spec, err := color.Decode(table)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: roles.%s: %v", where, key, err))
			continue
		}
		style, err := spec.Resolve(color.Names{Colors: t.Names.Colors, Styles: baseRoles})
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: roles.%s: %v", where, key, err))
			continue
		}
		t.Names.Styles[key] = style
		t.Specs[key] = spec
	}
	return t, problems
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
