package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) Locations {
	t.Helper()
	root := t.TempDir()
	l := Locations{
		Override: filepath.Join(root, "shared"),
		Config:   filepath.Join(root, "config"),
	}
	write(t, filepath.Join(l.Override, "delta"), "name: delta\ndescription: A pager\n+ for git\narch: git-delta\nvoid: delta\n")
	write(t, filepath.Join(l.Override, "bat"), "# a comment\nname: bat\narch: bat\nvoid: bat\r\n")
	write(t, filepath.Join(l.Override, "foo-bin"), "name: foo\naur: foo-bin\n")
	write(t, filepath.Join(l.Personal(), "bat"), "name: Bat\ndescription: Mine\tand tabbed\narch: bat\n")
	write(t, filepath.Join(l.GroupsDir(), "base"), "bat # the cat\n\n  delta\n")
	write(t, filepath.Join(l.GroupsDir(), "extra"), "foo-bin\n")
	return l
}

func TestLoad(t *testing.T) {
	l := setup(t)
	table, err := l.Load()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, row := range table.Rows {
		ids = append(ids, row[0])
	}
	// The user's files first, then the shared ones they do not replace.
	if strings.Join(ids, " ") != "bat delta foo-bin" {
		t.Errorf("ids = %v", ids)
	}
	bat, delta := table.Rows[0], table.Rows[1]
	if table.Get(bat, "name") != "Bat" || table.Get(bat, "description") != "Mine and tabbed" {
		t.Errorf("bat = %v", bat)
	}
	if table.Get(delta, "description") != "A pager for git" || table.Get(delta, "arch") != "git-delta" {
		t.Errorf("delta = %v", delta)
	}
}

func TestShared(t *testing.T) {
	root := t.TempDir()
	l := Locations{ExeDir: filepath.Join(root, "bin"), Cache: filepath.Join(root, "cache")}
	if got := l.Shared(); got != filepath.Join(root, "share", "upkg", "packages") {
		t.Errorf("installed: %s", got)
	}
	write(t, filepath.Join(root, "cache", "catalog", "bat"), "name: bat\n")
	if got := l.Shared(); got != filepath.Join(root, "cache", "catalog") {
		t.Errorf("synced: %s", got)
	}
	write(t, filepath.Join(root, "bin", "packages", "bat"), "name: bat\n")
	if got := l.Shared(); got != filepath.Join(root, "bin", "packages") {
		t.Errorf("checkout: %s", got)
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "good"), "name: good\n+ more\n# note\n")
	write(t, filepath.Join(dir, "Bad"), "name: x\nname: y\nweird: z\nno colon\nurl: a\tb\n+ c\td\n# e\tf\n")
	problems := Check([]string{filepath.Join(dir, "good"), filepath.Join(dir, "Bad")})
	text := strings.Join(problems, "\n")
	for _, want := range []string{
		"Bad: bad id", ":2: repeated field \"name\"", ":3: unknown field \"weird\"",
		":4: not \"field: value\": no colon", ":5: a tab in the value",
		":6: a tab in the value",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if len(problems) != 6 {
		t.Errorf("%d problems:\n%s", len(problems), text)
	}
}

func TestGroups(t *testing.T) {
	l := setup(t)
	ids, err := l.GroupIDs("base", "extra")
	if err != nil || strings.Join(ids, " ") != "bat delta foo-bin" {
		t.Errorf("ids = %v, %v", ids, err)
	}
	if names := l.GroupNames(); strings.Join(names, " ") != "base extra" {
		t.Errorf("names = %v", names)
	}
	if _, err := l.GroupIDs("nope"); err == nil || err.(*Error).Code != 2 {
		t.Errorf("err = %v", err)
	}
	if _, err := l.GroupIDs(); err == nil || err.(*Error).Code != 1 {
		t.Errorf("no groups: err = %v", err)
	}
}

func TestNames(t *testing.T) {
	l := setup(t)
	table, _ := l.Load()
	names, missing := Names(table, "void", []string{"delta", "foo-bin", "fd", "bat"})
	var got []string
	for _, n := range names {
		if n.Unknown != "" {
			got = append(got, "?"+n.Unknown)
		} else {
			got = append(got, strings.Join(n.Names, "+"))
		}
	}
	// bat has no void name in the user's file; foo-bin none at all.
	if strings.Join(got, " ") != "delta ?fd" || strings.Join(missing, " ") != "foo-bin bat" {
		t.Errorf("names %v, missing %v", got, missing)
	}
	// On Arch, a package with an AUR name is not missing.
	_, missing = Names(table, "arch", []string{"foo-bin"})
	if len(missing) != 0 {
		t.Errorf("arch missing %v", missing)
	}
	if unknown := Unknown(table, []string{"bat", "nope"}); strings.Join(unknown, " ") != "nope" {
		t.Errorf("unknown = %v", unknown)
	}
}
