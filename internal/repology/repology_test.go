package repology

import (
	"encoding/json"
	"testing"
)

func packages(t *testing.T, text string) []Package {
	t.Helper()
	var p []Package
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPick(t *testing.T) {
	fd := packages(t, `[
		{"repo":"arch","srcname":"fd","binname":"fd"},
		{"repo":"debian_13","srcname":"rust-fd-find","binnames":["fd-find"]},
		{"repo":"void_x86_64","srcname":"fd","binname":"fd"},
		{"repo":"aur","srcname":"fd-git","binname":"fd-git"}
	]`)
	for _, c := range []struct{ repo, project, arch, want string }{
		{"debian_13", "fd-find", "fd", "fd-find"},
		{"void_x86_64", "fd-find", "fd", "fd"},
		{"aur", "fd-find", "", ""}, // -git builds are not picked
	} {
		if got := Pick(fd, c.repo, c.project, c.arch); got != c.want {
			t.Errorf("Pick(%s, %s, %s) = %q, want %q", c.repo, c.project, c.arch, got, c.want)
		}
	}
	zsh := packages(t, `[
		{"repo":"arch","srcname":"zsh","binnames":["zsh","zsh-doc"]},
		{"repo":"debian_13","srcname":"zsh","binnames":["zsh","zsh-common","zsh-doc","zsh-dev"]}
	]`)
	if got := Pick(zsh, "debian_13", "zsh", "zsh-doc"); got != "zsh-doc" {
		t.Errorf("zsh-doc: %q", got)
	}
	if got := Pick(zsh, "debian_13", "zsh", "zsh"); got != "zsh" {
		t.Errorf("zsh: %q", got)
	}
	// A part of a split project names only itself: python-foo's project is
	// foo, which Arch also has, so no other name will do.
	split := packages(t, `[
		{"repo":"arch","srcname":"foo","binnames":["foo","python-foo"]},
		{"repo":"debian_13","srcname":"foo","binnames":["foo"]}
	]`)
	if got := Pick(split, "debian_13", "foo", "python-foo"); got != "" {
		t.Errorf("split: %q", got)
	}
}

// Choose is sure of an exact name, of none, or of a lone candidate; else
// it names the candidates.
func TestChoose(t *testing.T) {
	fonts := packages(t, `[
		{"repo":"arch","srcname":"noto-fonts","binname":"noto-fonts"},
		{"repo":"debian_13","srcname":"fonts-noto","binnames":["fonts-noto-core","fonts-noto-extra","fonts-noto-ui-core"]},
		{"repo":"void_x86_64","srcname":"noto-fonts-ttf","binname":"noto-fonts-ttf"}
	]`)
	for _, c := range []struct {
		repo, project, arch string
		sure                bool
		candidates          int
	}{
		{"arch", "fonts:noto", "noto-fonts", true, 1},
		{"void_x86_64", "fonts:noto", "noto-fonts", true, 1},
		{"debian_13", "fonts:noto", "noto-fonts", false, 3},
		{"openbsd", "fonts:noto", "noto-fonts", true, 0},
	} {
		name, candidates, sure := Choose(fonts, c.repo, c.project, c.arch)
		if sure != c.sure || len(candidates) != c.candidates {
			t.Errorf("%s: %q %v sure %v", c.repo, name, candidates, sure)
		}
	}
}

func TestWeak(t *testing.T) {
	for name, want := range map[string]bool{
		"libfoo": true, "libfoo-bin": false, "gir1.2-foo": true, "foo+bar": true,
		"foo-dev": true, "foo-doc": true, "foo": false,
	} {
		if got := weak(name, "foo"); got != want {
			t.Errorf("weak(%q) = %v", name, got)
		}
	}
	if weak("zsh-doc", "zsh-doc") {
		t.Error("zsh-doc is weak for Arch's zsh-doc")
	}
}

func TestRepo(t *testing.T) {
	for _, c := range []struct{ column, system, override, want string }{
		{"arch", "arch", "", "arch"}, {"aur", "arch", "", "aur"},
		{"debian", "arch", "", "debian_unstable"}, {"fedora", "arch", "", "fedora_rawhide"},
		{"debian", "debian", "ubuntu_24_04", "ubuntu_24_04"},
		{"void", "arch", "", "void_x86_64"},
	} {
		if got := Repo(c.column, c.system, c.override); got != c.want {
			t.Errorf("Repo(%s on %s) = %q, want %q", c.column, c.system, got, c.want)
		}
	}
}

func TestRedirectAnswer(t *testing.T) {
	for _, c := range []struct {
		status   int
		location string
		project  string
		known    bool
	}{
		{302, "https://repology.org/api/v1/project/fd-find", "fd-find", true},
		{302, "https://repology.org/api/v1/project/fonts%3Anoto-emoji", "fonts:noto-emoji", true},
		{404, "", "", true},
		{503, "", "", false},
		{200, "", "", false},
	} {
		project, known := redirectAnswer(c.status, c.location)
		if project != c.project || known != c.known {
			t.Errorf("redirectAnswer(%d, %q) = %q, %v; want %q, %v",
				c.status, c.location, project, known, c.project, c.known)
		}
	}
}

// Another system's rolling repository is its newest release a project is
// in; without one, the rolling repository; others stay.
func TestNewest(t *testing.T) {
	packages := []Package{{Repo: "debian_12"}, {Repo: "debian_14"}, {Repo: "debian_13"},
		{Repo: "debian_unstable"}, {Repo: "fedora_9"}, {Repo: "ubuntu_26_04"}}
	for repo, want := range map[string]string{
		"debian_unstable": "debian_14", "fedora_rawhide": "fedora_9", "arch": "arch", "debian_13": "debian_13",
	} {
		if got := Newest(packages, repo); got != want {
			t.Errorf("Newest(%s) = %s, want %s", repo, got, want)
		}
	}
	if got := Newest(packages[3:4], "debian_unstable"); got != "debian_unstable" {
		t.Errorf("no release: %s", got)
	}
}
