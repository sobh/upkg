package recipe

import (
	"strings"
	"testing"
)

// Parse finds the first forge repository among the sources, their prefixes
// gone and simple variables filled in; none for sources off the forges.
func TestParse(t *testing.T) {
	for _, c := range []struct{ name, pkgbuild, want string }{
		{"helix", `pkgname=helix
pkgver=25.07.1
url="https://helix-editor.com"
source=("$pkgname-$pkgver.tar.gz::https://github.com/helix-editor/helix/archive/$pkgver.tar.gz"
        'fix-gotmpl-grammar-source.patch')`, "https://github.com/helix-editor/helix"},
		{"git", `_name=foot
source=("git+https://codeberg.org/dnkl/${_name}.git#tag=1.0")`, "https://codeberg.org/dnkl/foot"},
		{"per architecture", `source_x86_64=(https://gitlab.com/group/tool/-/archive/v1/tool-v1.tar.gz)`,
			"https://gitlab.com/group/tool"},
		{"url", `url=https://github.com/a/b
source=("$url/releases/download/v1/b.tar.gz")`, "https://github.com/a/b"},
		{"off the forges", `source=(https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz)`, ""},
		{"none", `pkgname=x`, ""},
	} {
		if got := Parse(c.pkgbuild); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Source reads the AUR's recipe by name, Arch's by name, else by its base,
// and caches the answer, none too, but not a failure.
func TestSource(t *testing.T) {
	var asked []string
	recipes := map[string]string{
		"https://aur.archlinux.org/cgit/aur.git/plain/PKGBUILD?h=yay":     `source=("git+https://github.com/Jguer/yay.git")`,
		archPKGBUILD("libsigc++"):                                         `source=(https://github.com/libsigcplusplus/libsigcplusplus/releases/x.tar.xz)`,
		archPKGBUILD("python-foo"):                                        `source=(https://github.com/o/foo/archive/1.tar.gz)`,
		"https://archlinux.org/packages/search/json/?name=python-foo-doc": `{"results": [{"pkgbase": "python-foo"}]}`,
		archPKGBUILD("bash"):                                              `source=(https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz)`,
	}
	c := &Client{Root: t.TempDir(), Override: true, Fetch: func(address string) ([]byte, bool) {
		asked = append(asked, address)
		body, ok := recipes[address]
		return []byte(body), ok
	}}
	for _, p := range []struct{ repository, name, want string }{
		{"aur", "yay", "https://github.com/Jguer/yay"},
		{"extra", "libsigc++", "https://github.com/libsigcplusplus/libsigcplusplus"},
		{"extra", "python-foo-doc", "https://github.com/o/foo"},
		{"core", "bash", ""},
		{"extra", "gone", ""},
	} {
		if got := c.Source(p.repository, p.name); got != p.want {
			t.Errorf("%s %s: %q, want %q", p.repository, p.name, got, p.want)
		}
	}
	before := len(asked)
	if c.Source("aur", "yay") != "https://github.com/Jguer/yay" || c.Source("core", "bash") != "" || len(asked) != before {
		t.Errorf("not from the cache: asked %v", asked[before:])
	}
	if c.Cached("extra", "gone") {
		t.Error("a failure cached")
	}
	if !strings.Contains(strings.Join(asked, " "), "libsigcplusplus/-/raw") {
		t.Errorf("libsigc++'s project: %v", asked)
	}
}
