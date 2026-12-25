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
	write(t, dir, "hosts/laptop", "@base\n@desktop\ngnucash\n-tmux\n-sway\n~noto-emoji\n~git\n")
	items, err := Declared(dir, filepath.Join(dir, "hosts", "laptop"))
	if err != nil {
		t.Fatal(err)
	}
	if got := names(items); got != "git zsh ripgrep bat foot gnucash noto-emoji" {
		t.Errorf("declared: %s", got)
	}
	// ~ makes a dependency, unless the package is wanted by name too.
	if !items[6].AsDeps || items[0].AsDeps {
		t.Errorf("as dependencies: noto-emoji %v, git %v", items[6].AsDeps, items[0].AsDeps)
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
		"tilde":   {map[string]string{"hosts/h": "~\n"}, "~ takes a package's name"},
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

// -H is this host's file, -l a list or a path under the lists' directory.
func TestTarget(t *testing.T) {
	dir := "/c/upkg"
	for _, c := range []struct{ list, want string }{
		{"", "/c/upkg/hosts/t430"}, {"base", "/c/upkg/lists/base"}, {"hosts/hera", "/c/upkg/hosts/hera"},
	} {
		if got, err := Target(dir, "t430", c.list); err != nil || got != c.want {
			t.Errorf("%q: %s, %v", c.list, got, err)
		}
	}
	if _, err := Target(dir, "t430", "../x"); err == nil {
		t.Error("a path out of the directory")
	}
}

// Add appends what a file lacks, ~ for dependencies; a host's new file
// starts from the default.
func TestAddRemove(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "hosts/default", "@base\n")
	write(t, dir, "lists/base", "# every machine\ngit\n~fonts  # emoji\n")
	added, err := Add(dir, filepath.Join(dir, "lists", "base"), []string{"git", "htop"}, false)
	if err != nil || strings.Join(added, " ") != "htop" {
		t.Errorf("added %v, %v", added, err)
	}
	if added, _ := Add(dir, filepath.Join(dir, "hosts", "t430"), []string{"noto"}, true); strings.Join(added, " ") != "~noto" {
		t.Errorf("as dependencies: %v", added)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "hosts", "t430")); string(data) != "@base\n~noto\n" {
		t.Errorf("new host file: %q", data)
	}
	changed, err := Remove(Files(dir), []string{"fonts", "noto", "htop"})
	if err != nil || len(changed) != 2 {
		t.Errorf("changed %v, %v", changed, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "lists", "base")); string(data) != "# every machine\ngit\n" {
		t.Errorf("base: %q", data)
	}
}
