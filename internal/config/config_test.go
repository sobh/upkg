package config

import (
	"os"
	"path/filepath"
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

func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	user := write(t, dir, "user", "UPKG_OUTPUT=json\nUPKG_TABLE=plain\n")
	system := write(t, dir, "system", "UPKG_OUTPUT=text\nUPKG_TABLE=box\nUPKG_LINKS=off\n")
	settings, sources, problems := Load([]string{"UPKG_OUTPUT=human"}, user, system)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string][2]string{
		"UPKG_OUTPUT": {"human", Environment}, // the environment wins
		"UPKG_TABLE":  {"plain", user},        // the user's file over the system's
		"UPKG_LINKS":  {"off", system},        // the system's file alone
	} {
		if got := settings.Get(key); got != want[0] || sources[key] != want[1] {
			t.Errorf("%s = %q from %q, want %q from %q", key, got, sources[key], want[0], want[1])
		}
	}
	if _, set := sources["UPKG_CACHE"]; set {
		t.Error("UPKG_CACHE has a source, though nothing sets it")
	}
}

func TestParse(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config", `# a comment

  UPKG_COLORS = "name=1;36"
UPKG_TABLE='plain'
UPKG_LINKS=
BAD=1
nokey
`)
	settings, _, problems := Load(nil, file)
	if got := settings.Get("UPKG_TABLE"); got != "plain" {
		t.Errorf("UPKG_TABLE = %q, want unquoted plain", got)
	}
	if value, ok := settings.Lookup("UPKG_LINKS"); !ok || value != "" {
		t.Errorf("UPKG_LINKS = %q, %v; want set and empty", value, ok)
	}
	// "UPKG_COLORS " with a space before = is not a known key.
	if len(problems) != 3 {
		t.Fatalf("got %d problems, want 3: %v", len(problems), problems)
	}
	if problems[1].Line != 6 || problems[1].Text != "unknown setting: BAD" {
		t.Errorf("problem = %v", problems[1])
	}
}

func TestEnvironmentEmptyWins(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config", "UPKG_COLORS=name=1\n")
	settings, _, _ := Load([]string{"UPKG_COLORS="}, file)
	if value, ok := settings.Lookup("UPKG_COLORS"); !ok || value != "" {
		t.Errorf("UPKG_COLORS = %q, %v; want the environment's empty value", value, ok)
	}
}

// Within a file the last line of a key wins, as in a shell.
func TestLastLineWins(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config", "UPKG_TABLE=plain\nUPKG_TABLE=box\n")
	if settings, _, _ := Load(nil, file); settings.Get("UPKG_TABLE") != "box" {
		t.Errorf("UPKG_TABLE = %q, want the last line's box", settings.Get("UPKG_TABLE"))
	}
	other := write(t, dir, "system", "UPKG_TABLE=plain\n")
	if settings, _, _ := Load(nil, file, other); settings.Get("UPKG_TABLE") != "box" {
		t.Errorf("UPKG_TABLE = %q, want the first file's box", settings.Get("UPKG_TABLE"))
	}
}

func TestUserFile(t *testing.T) {
	if got := UserFile([]string{"XDG_CONFIG_HOME=/x", "HOME=/h"}); got != "/x/upkg/config" {
		t.Errorf("got %q", got)
	}
	if got := UserFile([]string{"HOME=/h"}); got != "/h/.config/upkg/config" {
		t.Errorf("got %q", got)
	}
}
