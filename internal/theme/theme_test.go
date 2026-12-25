package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/color"
)

func sgr(t *testing.T, th *Theme, spec color.Spec) string {
	t.Helper()
	s, err := spec.Resolve(th.Names)
	if err != nil {
		t.Fatalf("%+v: %v", spec, err)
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
	if got := sgr(t, dark, color.Spec{Foreground: "accent", Bold: true}); got != "1;35" {
		t.Errorf("dark bold accent: %q", got)
	}
	if got := sgr(t, dark, color.Spec{Background: "zebra"}); got != "48;5;236" {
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
warn = { fg = "accent", bold = true }
bad = { fg = "purple" }
muted = "dim"
`), 0o644)
	os.WriteFile(filepath.Join(dir, "paper.toml"), []byte(`extends = "light"
colors = 1
[roles]
accent = { fg = "frost" }
`), 0o644)
	nord, problems := Load("nord", []string{dir})
	if len(problems) != 2 || !strings.Contains(problems[0].Error(), "roles.bad: fg: not a color, a role, or a palette's: purple") ||
		!strings.Contains(problems[1].Error(), "roles.muted: not a style table") {
		t.Errorf("problems: %v", problems)
	}
	for spec, want := range map[color.Spec]string{
		{Foreground: "accent"}: "1;38;2;136;192;208", // its own
		{Foreground: "warn"}:   "1;35",               // the base's accent, not its own
		{Foreground: "bad"}:    "31",                 // the base's, for its bad one
		{Foreground: "muted"}:  "2",                  // the base's, for its words
		{Background: "zebra"}:  "48;5;236",           // the base's
	} {
		if got := sgr(t, nord, spec); got != want {
			t.Errorf("nord %+v: %q, want %q", spec, got, want)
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
