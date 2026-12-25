package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The environment wins, then the user's file, then the system's, key by
// key, a table's entries each.
func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	user := write(t, dir, "user", "output = \"json\"\ntable = \"plain\"\n[style.labels]\nrepository = \"REPOSITORY\"\n")
	system := write(t, dir, "system", "output = \"text\"\ntable = \"box\"\nlinks = \"off\"\n"+
		"[style.labels]\nrepository = \"R\"\ninstalled = \"I\"\n")
	settings, sources, problems := Load([]string{"UPKG_OUTPUT=human"}, user, system)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string][2]string{
		"output":                  {"human", Environment}, // the environment wins
		"table":                   {"plain", user},        // the user's file over the system's
		"links":                   {"off", system},        // the system's file alone
		"style.labels.repository": {"REPOSITORY", user},
		"style.labels.installed":  {"I", system}, // a table merged entry by entry
	} {
		if got := settings.Get(key); got != want[0] || sources[key] != want[1] {
			t.Errorf("%s = %q from %q, want %q from %q", key, got, sources[key], want[0], want[1])
		}
	}
	if _, set := sources["cache"]; set {
		t.Error("cache has a source, though nothing sets it")
	}
	if labels := settings.Table("style.labels"); len(labels) != 2 || labels["installed"] != "I" {
		t.Errorf("labels = %v", labels)
	}
}

// TOML's types become text: numbers, booleans, lists joined by commas;
// nested tables under a table become dotted keys.
func TestTypes(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config.toml", `footer = 9
[columns]
ls = ["name", "size"]
[repology]
enabled = false
[style.fields]
name = "1;36"
action.drift = "33"
`)
	settings, _, problems := Load(nil, file)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string]string{
		"footer": "9", "columns.ls": "name,size", "repology.enabled": "false",
		"style.fields.name": "1;36", "style.fields.action.drift": "33",
	} {
		if got := settings.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if settings.Enabled("repology.enabled") {
		t.Error("repology is enabled")
	}
}

// Wrong types and unknown keys are problems with their lines; the rest of
// the file still counts.
func TestProblems(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config.toml", `# settings
footer = "many"
bogus = 1
table = "plain"

[columns]
ls = "name"
find = ["name", 2]

[style]
bogus = "dark"
`)
	settings, _, problems := Load(nil, file)
	var got []string
	for _, p := range problems {
		got = append(got, strings.TrimPrefix(p.Error(), file))
	}
	want := []string{
		":3: unknown setting: bogus",
		":8: columns.find: not a list of strings: [name 2]",
		":7: columns.ls: not a list of strings: name",
		":2: footer: not a number: many",
		":11: unknown setting: style.bogus",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if settings.Get("table") != "plain" {
		t.Errorf("table = %q", settings.Get("table"))
	}
	machine := write(t, dir, "machine.toml", "system = \"arch\"\nhost = \"t430\"\n")
	if settings, _, problems := Load(nil, machine); len(problems) != 2 || settings.Get("host") != "" ||
		problems[0].Error() != machine+":2: host is this machine's: set UPKG_HOST in the environment" {
		t.Errorf("the machine's settings: %v", problems)
	}
	bad := write(t, dir, "bad.toml", "table = \"a\"\ntable = \"b\"\n")
	if _, _, problems := Load(nil, bad); len(problems) != 1 || problems[0].Line != 2 {
		t.Errorf("a key twice: %v", problems)
	}
}

// The environment: an empty value is set and hides the files; booleans
// take on and off; lists take commas or spaces.
func TestEnvironment(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config.toml", "table = \"plain\"\n")
	settings, _, problems := Load([]string{"UPKG_TABLE=", "UPKG_REPOLOGY=off",
		"UPKG_LS_COLUMNS=name, size version"}, file)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if value, ok := settings.Lookup("table"); !ok || value != "" {
		t.Errorf("table = %q, %v; want the environment's empty value", value, ok)
	}
	if settings.Get("repology.enabled") != "false" || settings.Get("columns.ls") != "name,size,version" {
		t.Errorf("settings = %v", settings)
	}
	if _, _, problems := Load([]string{"UPKG_REPOLOGY=maybe"}); len(problems) != 1 ||
		problems[0].Error() != "environment: UPKG_REPOLOGY: not on or off: maybe" {
		t.Errorf("problems = %v", problems)
	}
}

// A style is words, or a table of fg, bg, and attributes, written as words;
// another table under style.fields holds fields, as action holds drift.
func TestStyleTables(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config.toml", `[style.fields]
name = { fg = "#c678dd", bold = true }
zebra = { bg = "color236" }
action.drift = { fg = "yellow", bold = true, underline = false }
action.remove = "bold red"
version = { fg = "red", bold = "yes" }
size = { fg = "dark red" }

[style.fields.url]
fg = "blue"
underline = true
`)
	settings, _, problems := Load(nil, file)
	for key, want := range map[string]string{
		"style.fields.name": "bold #c678dd", "style.fields.zebra": "bg color236",
		"style.fields.action.drift": "bold yellow", "style.fields.action.remove": "bold red",
		"style.fields.url": "underline blue",
	} {
		if got := settings.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	var got []string
	for _, p := range problems {
		got = append(got, strings.TrimPrefix(p.Error(), file))
	}
	want := ":7: style.fields.size: fg: not a color: dark red\n:6: style.fields.version: bold: not true or false: yes"
	if strings.Join(got, "\n") != want {
		t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
}

func TestUserFile(t *testing.T) {
	if got := UserFile([]string{"XDG_CONFIG_HOME=/x", "HOME=/h"}); got != "/x/upkg/config.toml" {
		t.Errorf("got %q", got)
	}
	if got := UserFile([]string{"HOME=/h"}); got != "/h/.config/upkg/config.toml" {
		t.Errorf("got %q", got)
	}
}
