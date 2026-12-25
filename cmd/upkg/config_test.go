package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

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
	setting := regexp.MustCompile(`(?m)^# ([A-Za-z][\w.-]* = )`)
	file := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(file, []byte(setting.ReplaceAllString(text, "$1")), 0o644)
	settings, _, problems := config.Load(nil, file)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string]string{
		"table": "box", "footer": "4", "repology.enabled": "true",
		"columns.ls": lsColumns, "style.labels.repository": "REPO", "style.fields.action.drift": "bold yellow",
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
