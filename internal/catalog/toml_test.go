package catalog

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTOML(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "bat.toml")
	write(t, file, `# a comment
name = "bat"
description = "Cat clone\twith wings"
tags = ["dev", "pager"]
groups = ["base"]
stars = 61872
arch = "bat"
debian = ["bat", "bat-extras"]
`)
	values, err := Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"name": "bat", "description": "Cat clone with wings", "tags": "dev, pager",
		"groups": "base", "stars": "61872", "arch": "bat", "debian": "bat bat-extras",
	}
	for field, value := range want {
		if values[field] != value {
			t.Errorf("%s = %q; want %q", field, values[field], value)
		}
	}
	write(t, file, "name = \n")
	if _, err := Parse(file); err == nil {
		t.Error("a syntax error parsed")
	}
}

// Only *.toml files are package files, in id order; the user's replaces a
// shared one.
func TestPackageFiles(t *testing.T) {
	l := setup(t)
	write(t, filepath.Join(l.Override, "bat-extras.toml"), "name = \"bat-extras\"\n")
	write(t, filepath.Join(l.Override, "README"), "not a package\n")
	write(t, filepath.Join(l.Override, "old"), "name: old\n")
	table, err := l.Load()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, row := range table.Rows {
		ids = append(ids, row[0]+"="+table.Get(row, "name"))
	}
	if got := strings.Join(ids, " "); got != "bat=Bat bat-extras=bat-extras delta=delta foo-bin=foo" {
		t.Errorf("rows = %s", got)
	}
	if got := File(l.Personal(), "delta"); got != filepath.Join(l.Personal(), "delta.toml") {
		t.Errorf("File(delta) = %s", got)
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "good.toml"), "name = \"good\"\ntags = [\"a\"]\nloc = 3\narch = [\"a\", \"b\"]\n")
	write(t, filepath.Join(dir, "Bad.toml"), "name = 1\ntags = \"a\"\nloc = \"3\"\nweird = \"z\"\nurl = \"a\\tb\"\n")
	write(t, filepath.Join(dir, "broken.toml"), "name = \"x\"\nname = \"y\"\n")
	write(t, filepath.Join(dir, "words.toml"), "tags = [\"dev search\", \"\", \"a,b\"]\ngroups = [\"base\"]\n")
	files := []string{"good.toml", "Bad.toml", "broken.toml", "words.toml"}
	for i, file := range files {
		files[i] = filepath.Join(dir, file)
	}
	problems := Check(files)
	text := strings.Join(problems, "\n")
	for _, want := range []string{
		"Bad.toml: bad id", "Bad.toml: \"loc\" is not an integer",
		"Bad.toml: \"name\" is not a string", "Bad.toml: \"tags\" is not an array of strings",
		"Bad.toml: unknown field \"weird\"", "Bad.toml: a tab or line break in \"url\"",
		"broken.toml: toml:", `words.toml: "tags" has "dev search": one word per item`,
		`words.toml: "tags" has "": one word`, `words.toml: "tags" has "a,b": one word`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if len(problems) != 10 {
		t.Errorf("%d problems:\n%s", len(problems), text)
	}
}

func TestBytes(t *testing.T) {
	for _, test := range []struct{ size, want string }{
		{"6.91 MiB", "7245660"}, {"4284.55 KiB", "4387379"}, {"5388KB", "5517312"},
		{"1.5 GiB", "1610612736"}, {"12 MB", "12582912"}, {"512", "512"}, {"512 B", "512"},
		{"0.00 MiB", "0"}, {"", ""}, {"big", ""}, {"3 parsecs", ""},
	} {
		if got := Bytes(test.size); got != test.want {
			t.Errorf("Bytes(%q) = %q; want %q", test.size, got, test.want)
		}
	}
}

func TestLine(t *testing.T) {
	for _, test := range []struct{ field, value, want string }{
		{"description", `A "quoted" pager`, `description = "A \"quoted\" pager"`},
		{"stars", "61872", "stars = 61872"},
		{"size", "7245660", "size = 7245660"},
		{"tags", "dev, pager", `tags = ["dev", "pager"]`},
		{"arch", "bat", `arch = "bat"`},
		{"debian", "bat bat-extras", `debian = ["bat", "bat-extras"]`},
	} {
		if got, err := Line(test.field, test.value); err != nil || got != test.want {
			t.Errorf("Line(%s, %q) = %s, %v; want %s", test.field, test.value, got, err, test.want)
		}
	}
	if _, err := Line("stars", "61.9k"); err == nil {
		t.Error("stars took 61.9k")
	}
}
