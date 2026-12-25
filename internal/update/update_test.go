package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/output"
)

func TestRepoFromURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/BurntSushi/ripgrep":                      "https://github.com/BurntSushi/ripgrep",
		"git+https://github.com/sharkdp/bat.git#tag=v1":              "https://github.com/sharkdp/bat",
		"https://www.github.com/a/b/releases/download/x.tar.gz":      "https://github.com/a/b",
		"https://codeberg.org/dnkl/foot/archive/1.0.tar.gz":          "https://codeberg.org/dnkl/foot",
		"https://git.sr.ht/~sircmpwn/scdoc/archive/1.0.tar.gz":       "https://git.sr.ht/~sircmpwn/scdoc",
		"https://gitlab.gnome.org/GNOME/evince/-/archive/1/x.tar.gz": "https://gitlab.gnome.org/GNOME/evince",
		"https://salsa.debian.org/debian/devscripts.git":             "https://salsa.debian.org/debian/devscripts",
		"https://www.zsh.org/":                                       "",
		"https://github.com/":                                        "",
	} {
		if got := RepoFromURL(in); got != want {
			t.Errorf("RepoFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRecipe(t *testing.T) {
	pkgbuild := `pkgname=bat
source=("$pkgname-$pkgver.tar.gz::https://github.com/sharkdp/${pkgname}/archive/v$pkgver.tar.gz"
        "https://github.com/someone/helper-scripts/raw/main/x.sh")
url='https://github.com/sharkdp/bat'`
	urls := RecipeURLs(pkgbuild, "bat")
	if len(urls) != 3 || !strings.Contains(urls[0], "/sharkdp/bat/") {
		t.Errorf("urls = %q", urls)
	}
	if got := recipeRepo(urls, "bat", "bat"); got != "https://github.com/sharkdp/bat" {
		t.Errorf("recipeRepo = %q", got)
	}
	// Only a repository named like the package, or a part of its name.
	if got := recipeRepo([]string{"https://github.com/x/helper-scripts"}, "bat", "bat"); got != "" {
		t.Errorf("unrelated = %q", got)
	}
	if got := recipeRepo([]string{"https://github.com/x/foo"}, "foo-bin", "Foo"); got != "https://github.com/x/foo" {
		t.Errorf("partial = %q", got)
	}
}

func TestClean(t *testing.T) {
	if got := Clean("  a\tb\n  c  "); got != "a b c" {
		t.Errorf("Clean = %q", got)
	}
}

// Values keep their kinds; one that spans lines is left for a person to set.
func TestSetField(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bat.toml")
	os.WriteFile(file, []byte("# a note\nname = \"bat\"\ndescription = \"old\"\narch = \"bat\"\n"), 0o600)
	for _, set := range [][2]string{
		{"description", "new \"one\""}, {"stars", "61872"}, {"url", "https://x"}, {"openbsd", "bat bat-extras"},
	} {
		if err := SetField(file, set[0], set[1]); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(file)
	want := "# a note\nname = \"bat\"\ndescription = \"new \\\"one\\\"\"\nurl = \"https://x\"\n" +
		"stars = 61872\narch = \"bat\"\nopenbsd = [\"bat\", \"bat-extras\"]\n"
	if string(data) != want {
		t.Errorf("file =\n%s\nwant\n%s", data, want)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("mode changed: %v", info.Mode().Perm())
	}
	// No copy is left beside the file.
	if entries, _ := os.ReadDir(filepath.Dir(file)); len(entries) != 1 {
		t.Errorf("files left: %v", entries)
	}
	if SetField(filepath.Join(filepath.Dir(file), "missing.toml"), "url", "x") == nil {
		t.Error("SetField of a missing file succeeded")
	}
	if SetField(file, "stars", "61.9k") == nil {
		t.Error("stars took 61.9k")
	}
	os.WriteFile(file, []byte("name = \"bat\"\narch = [\n  \"bat\",\n]\n"), 0o600)
	if err := SetField(file, "arch", "bat"); err == nil || !strings.Contains(err.Error(), "spans lines") {
		t.Errorf("err = %v", err)
	}
}

func TestMerge(t *testing.T) {
	u := &Updater{}
	table := output.Table{
		Fields: []string{"id", "description", "url", "repo", "language", "license", "size", "loc", "stars"},
		Rows: [][]string{
			{"a", "kept", "https://github.com/x/a", "https://github.com/x/a", "Go", "", "1.00 MiB", "", ""},
		},
	}
	fetched := [][]string{{"other", "https://a.org", "https://github.com/x/a", "Rust", "MIT", "2.00 MiB", "10", "5"}}
	var got []string
	for _, c := range u.merge(table, fetched) {
		got = append(got, c.Field+"="+c.Value)
	}
	// The description stays; the url only repeated the repository; the
	// language, size, loc, and stars refresh; the empty license fills.
	want := "url=https://a.org language=Rust license=MIT size=2.00 MiB loc=10 stars=5"
	if strings.Join(got, " ") != want {
		t.Errorf("changes = %s", strings.Join(got, " "))
	}
}

func TestFirstLine(t *testing.T) {
	for text, want := range map[string]string{
		"GNOME Character Map\r\n\r\n**No AI, period.**": "GNOME Character Map",
		"\n  one\ttwo  \nthree":                         "one two",
		"":                                              "",
	} {
		if got := firstLine(text); got != want {
			t.Errorf("firstLine(%q) = %q, want %q", text, got, want)
		}
	}
}
