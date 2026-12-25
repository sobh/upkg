package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/color"
)

func sgr(t *testing.T, th *Theme, spec string) string {
	t.Helper()
	s, err := color.ParseNames(spec, th.Names)
	if err != nil {
		t.Fatalf("%q: %v", spec, err)
	}
	return s.SGR(color.TrueColor)
}

// The built-in themes define every role, without problems.
func TestBuiltin(t *testing.T) {
	for _, name := range Builtin {
		th, problems := Load(name, nil)
		if len(problems) != 0 {
			t.Fatalf("%s: %v", name, problems)
		}
		if th.Background != name {
			t.Errorf("%s: background %s", name, th.Background)
		}
		for _, role := range Roles {
			if _, ok := th.Names.Styles[role]; !ok {
				t.Errorf("%s: no role %s", name, role)
			}
		}
	}
	dark, _ := Load("dark", nil)
	if got := sgr(t, dark, "bold accent"); got != "1;35" {
		t.Errorf("dark bold accent: %q", got)
	}
	if got := sgr(t, dark, "zebra"); got != "48;5;236" {
		t.Errorf("dark zebra: %q", got)
	}
}

// A user's theme extends the built-in one of its background, or another it
// names; its palette names colors for its roles; its problems keep the
// base's style.
func TestUserTheme(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "nord.toml"), []byte(`background = "dark"
[palette]
frost = "#88c0d0"
[roles]
accent = { fg = "frost", bold = true }
warn = "bold accent"
bad = "purple"
`), 0o644)
	os.WriteFile(filepath.Join(dir, "paper.toml"), []byte(`extends = "light"
colors = 1
[roles]
accent = "frost"
`), 0o644)
	nord, problems := Load("nord", []string{dir})
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "roles.bad: not a color, an attribute, or a name: purple") {
		t.Errorf("problems: %v", problems)
	}
	for spec, want := range map[string]string{
		"accent": "1;38;2;136;192;208", // its own
		"warn":   "1;35",               // the base's accent, not its own
		"bad":    "31",                 // the base's, for its bad one
		"zebra":  "48;5;236",           // the base's
	} {
		if got := sgr(t, nord, spec); got != want {
			t.Errorf("nord %s: %q, want %q", spec, got, want)
		}
	}
	paper, problems := Load("paper", []string{dir})
	if paper.Background != "light" || len(problems) != 2 {
		t.Errorf("paper: %s, %v", paper.Background, problems)
	}
	if _, problems := Load("../etc/passwd", []string{dir}); len(problems) != 1 {
		t.Errorf("a path for a name: %v", problems)
	}
	if _, problems := Load("missing", []string{dir}); len(problems) != 1 || !strings.Contains(problems[0].Error(), "no theme missing") {
		t.Errorf("missing: %v", problems)
	}
	os.WriteFile(filepath.Join(dir, "loop.toml"), []byte(`extends = "loop"`), 0o644)
	if _, problems := Load("loop", []string{dir}); len(problems) == 0 {
		t.Error("a theme that extends itself")
	}
}
