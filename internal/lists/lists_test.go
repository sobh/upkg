package lists

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	file := filepath.Join(dir, name)
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(items []Item) string {
	var out []string
	for _, item := range items {
		out = append(out, item.Name)
	}
	return strings.Join(out, " ")
}

// A host takes lists, nested ones too, adds packages, and drops some,
// whatever included them; each package once, in order.
func TestDeclared(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "lists/base", "# every machine\ngit\nzsh  # the shell\ntmux\n\n@cli\n")
	write(t, dir, "lists/cli", "ripgrep\nbat\ngit\n")
	write(t, dir, "lists/desktop", "foot\nsway\n")
	write(t, dir, "hosts/laptop", "@base\n@desktop\ngnucash\n-tmux\n-sway\n")
	items, err := Declared(dir, filepath.Join(dir, "hosts", "laptop"))
	if err != nil {
		t.Fatal(err)
	}
	if got := names(items); got != "git zsh ripgrep bat foot gnucash" {
		t.Errorf("declared: %s", got)
	}
	if items[1].Source != "lists/base:3" || items[5].Source != "hosts/laptop:3" {
		t.Errorf("sources: %s, %s", items[1].Source, items[5].Source)
	}
}

// A host's own file, else the default; neither is an error naming both.
func TestHostFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "hosts/default", "git\n")
	write(t, dir, "hosts/hera", "zsh\n")
	for host, want := range map[string]string{"hera": "hosts/hera", "other": "hosts/default"} {
		file, err := HostFile(dir, host)
		if err != nil || file != filepath.Join(dir, want) {
			t.Errorf("%s: %s, %v", host, file, err)
		}
	}
	empty := t.TempDir()
	if _, err := HostFile(empty, "hera"); err == nil || !strings.Contains(err.Error(), "hosts/default") {
		t.Errorf("neither: %v", err)
	}
}

func TestErrors(t *testing.T) {
	for name, test := range map[string]struct {
		files map[string]string
		want  string
	}{
		"cycle":   {map[string]string{"hosts/h": "@a\n", "lists/a": "@b\n", "lists/b": "@a\n"}, "lists/a includes itself: hosts/h → lists/a → lists/b → lists/a"},
		"missing": {map[string]string{"hosts/h": "@nope\n"}, "hosts/h:1: no list lists/nope"},
		"two":     {map[string]string{"hosts/h": "git zsh\n"}, "one name a line"},
		"path":    {map[string]string{"hosts/h": "@../x\n"}, "@ takes a list's name"},
		"drop":    {map[string]string{"hosts/h": "-\n"}, "- takes a package's name"},
	} {
		dir := t.TempDir()
		for file, text := range test.files {
			write(t, dir, file, text)
		}
		if _, err := Declared(dir, filepath.Join(dir, "hosts", "h")); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v; want %q", name, err, test.want)
		}
	}
}
