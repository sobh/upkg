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
	settings, problems := Load([]string{"UPKG_OUTPUT=human"}, user, system)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	for key, want := range map[string]string{
		"UPKG_OUTPUT": "human", // the environment wins
		"UPKG_TABLE":  "plain", // the user's file over the system's
		"UPKG_LINKS":  "off",   // the system's file alone
	} {
		if got := settings.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "config", `# a comment

  UPKG_COLORS = "name=1;36"
UPKG_HEADER='1;35'
UPKG_ZEBRA=
BAD=1
nokey
`)
	settings, problems := Load(nil, file)
	if got := settings.Get("UPKG_HEADER"); got != "1;35" {
		t.Errorf("UPKG_HEADER = %q, want unquoted 1;35", got)
	}
	if value, ok := settings.Lookup("UPKG_ZEBRA"); !ok || value != "" {
		t.Errorf("UPKG_ZEBRA = %q, %v; want set and empty", value, ok)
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
	file := write(t, dir, "config", "UPKG_ZEBRA=48;5;236\n")
	settings, _ := Load([]string{"UPKG_ZEBRA="}, file)
	if value, ok := settings.Lookup("UPKG_ZEBRA"); !ok || value != "" {
		t.Errorf("UPKG_ZEBRA = %q, %v; want the environment's empty value", value, ok)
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
