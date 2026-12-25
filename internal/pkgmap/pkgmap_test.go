package pkgmap

import (
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# packages.map
# The header stays first.
fd     repology=fd-find  arch=fd void=fd debian=fd-find fedora=fd-find openbsd=fd
code!  arch=code void=vscode debian=- fedora=- openbsd=-  # pinned whole
# fonts, split on Debian
noto   repology=fonts:noto arch=noto-fonts debian=fonts-noto-core,fonts-noto-extra! void=-
delta  repology=git-delta
`

func TestParse(t *testing.T) {
	m, err := Parse(sample, "packages.map")
	if err != nil {
		t.Fatal(err)
	}
	code := m.Find("code")
	if !code.Pinned || !code.Get("debian").Absent || code.Get("void").Names[0] != "vscode" || code.Trailing != "pinned whole" {
		t.Errorf("code: %+v", code)
	}
	noto := m.Find("noto")
	if d := noto.Get("debian"); !d.Pinned || strings.Join(d.Names, " ") != "fonts-noto-core fonts-noto-extra" {
		t.Errorf("noto debian: %+v", d)
	}
	if noto.Get("fedora").Resolved() || !noto.Get("void").Absent {
		t.Errorf("noto: fedora unresolved, void absent: %+v", noto.Systems)
	}
	if len(noto.Comments) != 1 || noto.Comments[0] != "# fonts, split on Debian" {
		t.Errorf("noto's comments: %q", noto.Comments)
	}
}

// Lines are written by id, each field in its order, comments kept with
// their lines.
func TestText(t *testing.T) {
	m, _ := Parse(sample, "packages.map")
	want := `# packages.map
# The header stays first.
code! arch=code void=vscode debian=- fedora=- openbsd=-  # pinned whole
delta repology=git-delta
fd repology=fd-find arch=fd void=fd debian=fd-find fedora=fd-find openbsd=fd
# fonts, split on Debian
noto repology=fonts:noto arch=noto-fonts void=- debian=fonts-noto-core,fonts-noto-extra!
`
	if got := m.Text(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	again, err := Parse(want, "again")
	if err != nil || again.Text() != want {
		t.Errorf("not stable: %v\n%s", err, again.Text())
	}
}

// A line is found by its id, any system's package, or its project, so a
// renamed id still matches what a list calls it; a project several lines
// share finds none.
func TestFind(t *testing.T) {
	m, _ := Parse(sample+"zsh repology=zsh arch=zsh\nzsh-doc repology=zsh arch=zsh-doc\n", "packages.map")
	for name, want := range map[string]string{
		"fd": "fd", "fd-find": "fd", "git-delta": "delta", "vscode": "code",
		"fonts-noto-extra": "noto", "fonts:noto": "noto", "nope": "", "zsh-doc": "zsh-doc",
	} {
		got := ""
		if e := m.Find(name); e != nil {
			got = e.ID
		}
		if got != want {
			t.Errorf("Find(%s) = %q; want %q", name, got, want)
		}
	}
}

// Pinned lines and fields are never set.
func TestSetPinned(t *testing.T) {
	m, _ := Parse(sample, "packages.map")
	if m.Find("code").Set("debian", Value{Names: []string{"code"}}) {
		t.Error("set a pinned line")
	}
	noto := m.Find("noto")
	if noto.Set("debian", Value{Names: []string{"x"}}) {
		t.Error("set a pinned field")
	}
	if !noto.Set("fedora", Value{Names: []string{"google-noto-sans-fonts"}}) || noto.Get("fedora").Names[0] != "google-noto-sans-fonts" {
		t.Error("an unresolved field not set")
	}
	if noto.Set("fedora", Value{Names: []string{"google-noto-sans-fonts"}}) {
		t.Error("the same value counted as a change")
	}
}

func TestParseErrors(t *testing.T) {
	for text, want := range map[string]string{
		"a arch=x\na void=y\n": "on another line too",
		"a mint=x\n":           "unknown field",
		"a arch\n":             "not FIELD=VALUE",
		"arch=x\n":             "starts with its id",
		"a arch=\n":            "not FIELD=VALUE",
	} {
		if _, err := Parse(text, "m"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v; want %q", text, err, want)
		}
	}
}

// A missing file is an empty map; one written reads back the same.
func TestReadWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "packages.map")
	m, err := Read(file)
	if err != nil || len(m.Entries()) != 0 {
		t.Fatalf("missing: %v, %v", m, err)
	}
	m.Add(&Entry{ID: "bat", Systems: map[string]Value{"arch": {Names: []string{"bat"}}}})
	if err := m.Write(file); err != nil {
		t.Fatal(err)
	}
	again, _ := Read(file)
	if again.Text() != "bat arch=bat\n" {
		t.Errorf("read back: %q", again.Text())
	}
}
