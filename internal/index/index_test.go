package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func row(name, repository string) []string {
	r := make([]string, Fields)
	r[Name], r[Repository] = name, repository
	return r
}

// Written sorted by name, a package's lines in their order; found by name
// and by prefix.
func TestWriteAndFind(t *testing.T) {
	root := t.TempDir()
	rows := [][]string{row("kitty", "extra"), row("bash", "core"), row("kitty-git", "aur"),
		row("bash", "testing"), row("kit", "aur"), row("zsh", "extra")}
	begun, err := Begin(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(root, rows, nil, begun); err != nil {
		t.Fatal(err)
	}
	x := Read(root)
	if x.Empty() || x.Current() {
		t.Fatalf("empty %v, current %v without package lists", x.Empty(), x.Current())
	}
	var names []string
	x.Each(func(line []byte) {
		names = append(names, string(Field(line, Name))+"/"+string(Field(line, Repository)))
	})
	if got := strings.Join(names, " "); got != "bash/core bash/testing kit/aur kitty/extra kitty-git/aur zsh/extra" {
		t.Errorf("order: %s", got)
	}
	for key, want := range map[string]string{"bash": "core testing", "kitty": "extra", "zsh": "extra",
		"a": "", "kitt": "", "zzz": ""} {
		var got []string
		for _, r := range x.Rows(key) {
			if len(r) != Fields {
				t.Errorf("%s: %d fields", key, len(r))
			}
			got = append(got, r[Repository])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("Rows(%s) = %v; want %s", key, got, want)
		}
	}
	for prefix, want := range map[string]string{"kit": "kit kitty kitty-git", "b": "bash",
		"": "bash kit kitty kitty-git zsh", "q": "", "zz": ""} {
		if got := strings.Join(x.Names(prefix), " "); got != want {
			t.Errorf("Names(%q) = %s; want %s", prefix, got, want)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

// The package manager's fields count while every list is there and not
// newer than the index.
func TestCurrent(t *testing.T) {
	root := t.TempDir()
	db := filepath.Join(root, "core.db")
	os.WriteFile(db, []byte("x"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(db, old, old)
	begun, _ := Begin(root)
	Write(root, [][]string{row("bash", "core")}, []string{db}, begun)
	if !Read(root).Current() {
		t.Fatal("not current")
	}
	future := time.Now().Add(time.Minute)
	os.Chtimes(db, future, future)
	if x := Read(root); x.Current() || len(x.Rows("bash")) != 1 {
		t.Error("current with a newer list, or unread")
	}
	os.Remove(db)
	if Read(root).Current() {
		t.Error("current with a missing list")
	}
	if !Read(t.TempDir()).Empty() {
		t.Error("an index without a file")
	}
}

func TestField(t *testing.T) {
	line := []byte("a\tb\t\td")
	for i, want := range []string{"a", "b", "", "d", ""} {
		if got := string(Field(line, i)); got != want {
			t.Errorf("Field(%d) = %q; want %q", i, got, want)
		}
	}
}
