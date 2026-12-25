package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/color"
	"github.com/sobh/upkg/internal/config"
)

// config defaults is a config.toml that, uncommented, sets every setting a
// file may hold to its default, with no problems; and fits 80 columns.
func TestConfigDefaults(t *testing.T) {
	a := &app{settings: config.Settings{}, sources: config.Sources{}, env: map[string]string{"HOME": "/home/me"},
		system: "debian"}
	text := a.configTOML(false)
	for _, line := range strings.Split(text, "\n") {
		if len(line) > 80 && strings.HasPrefix(line, "# ") && !strings.Contains(line, " = ") {
			t.Errorf("a comment over 80 columns: %s", line)
		}
	}
	setting := regexp.MustCompile(`(?m)^# ([A-Za-z][\w.-]* *= )`)
	file := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(file, []byte(setting.ReplaceAllString(text, "$1")), 0o644)
	settings, _, problems := config.Load(nil, file)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string]string{
		"table": "box", "footer": "4", "repology.enabled": "true",
		"columns.ls": lsColumns, "style.labels.repository": "REPO", "style.fields.action.drift": color.Spec{Foreground: "warn", Bold: true}.Encode(),
	} {
		if got := settings.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, k := range config.Keys {
		if _, set := settings[k.Name]; set && k.EnvOnly {
			t.Errorf("%s is written, though environment only", k.Name)
		}
	}
}

// The docs' full config.toml is config defaults' text with its settings
// uncommented, to read, without the header that says to; -update rewrites
// it.
func TestConfigDocs(t *testing.T) {
	const doc = "../../docs/configuration.md"
	a := &app{settings: config.Settings{}, sources: config.Sources{}, env: map[string]string{"HOME": "/home/me"},
		system: "debian"}
	data, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile("(?s)(<!-- upkg config defaults:[^\n]*-->\n\n```toml\n)(.*?)(```\n)")
	m := block.FindSubmatch(data)
	if m == nil {
		t.Fatalf("%s: no config defaults block", doc)
	}
	text := a.configTOML(false)
	text = text[strings.Index(text, "# ===="):]
	want := regexp.MustCompile(`(?m)^# ([A-Za-z][\w.-]* *= )`).ReplaceAllString(text, "$1")
	if string(m[2]) == want {
		return
	}
	if !*rewrite {
		t.Fatalf("%s differs from config defaults: run go test ./cmd/upkg -update", doc)
	}
	data = block.ReplaceAllLiteral(data, []byte(string(m[1])+want+string(m[3])))
	if err := os.WriteFile(doc, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
