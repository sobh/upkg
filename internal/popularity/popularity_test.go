package popularity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/output"
)

func TestScale(t *testing.T) {
	for share, want := range map[float64]float64{100: 100, 10: 80, 1: 60, 0.1: 40, 0.001: 0, 0.0001: 0, 0: 0, 1000: 100} {
		if got := Scale(share); got < want-1e-9 || got > want+1e-9 {
			t.Errorf("Scale(%v) = %v, want %v", share, got, want)
		}
	}
}

func sources(t *testing.T) (string, *Sources) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pkgstats.tsv": "ripgrep\t79.79\nyay-bin\t6.89\npython-requests\t90.32\n",
		"popcon.tsv":   "ripgrep\t15069\t5192\ndpkg\t299082\t273711\npython3-requests\t100000\t1\n",
		"popcon.total": "299082\n",
		"aur.tsv":      "yay-bin\t372\t2.559136\t13.1.0-1\t\thttps://github.com/Jguer/yay\nold\t1\t0.000058\t1-1\tflagged\t\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, Read(dir)
}

func TestPopularity(t *testing.T) {
	_, s := sources(t)
	fields, rank := s.Popularity(Names{"ripgrep", "ripgrep", "ripgrep"})
	if fields[0] != "79.79%" || fields[1] != "5.04%" || rank != "86" {
		t.Errorf("ripgrep: %q, %s", fields, rank)
	}
	fields, rank = s.Popularity(Names{"nothing", "nothing", "old"})
	if fields[2] != "1" || fields[3] != "0.00" || rank != "0" {
		t.Errorf("AUR only: %q, %s", fields, rank)
	}
	if _, rank = s.Popularity(Names{"none", "none", "none"}); rank != "" {
		t.Errorf("unknown: rank %q", rank)
	}
}

func TestIndex(t *testing.T) {
	dir, s := sources(t)
	cat := output.Table{
		Fields: []string{"id", "url", "repo", "stars", "arch", "aur", "debian"},
		Rows:   [][]string{{"rg", "", "https://github.com/BurntSushi/ripgrep", "71144", "ripgrep", "", "ripgrep"}},
	}
	homepages := map[string]Homepage{
		"ripgrep":         {Page: "https://archlinux.org/packages/extra/x86_64/ripgrep/", Home: "https://example.org"},
		"python-requests": {Home: "https://github.com/psf/requests.git"},
	}
	err := Index(dir, "arch", cat, []string{"ripgrep", "yay-bin", "python-requests", "old"},
		map[string]bool{"ripgrep": true}, homepages, s)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "index.tsv"))
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	want := []string{
		// The catalog's repository wins as the source; its url is empty, so
		// the homepage is the package manager's.
		"ripgrep\t79.79%\t5.04%\t\t\t71144\t86\tupstream\thttps://example.org\thttps://github.com/BurntSushi/ripgrep\thttps://archlinux.org/packages/extra/x86_64/ripgrep/",
		"yay-bin\t6.89%\t\t372\t2.56\t\t77\t\thttps://github.com/Jguer/yay\thttps://github.com/Jguer/yay\t",
		// python-requests is python3-requests on Debian; .git leaves the
		// source.
		"python-requests\t90.32%\t33.44%\t\t\t\t95\t\thttps://github.com/psf/requests.git\thttps://github.com/psf/requests\t",
		"old\t\t\t1\t0.00\t\t0\tflagged\t\t\t",
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lines:\n%s", len(lines), data)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i, lines[i], want[i])
		}
	}
}

func TestForgeRepository(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/BurntSushi/ripgrep/tree/master": "https://github.com/BurntSushi/ripgrep",
		"https://codeberg.org/dnkl/foot.git":                "https://codeberg.org/dnkl/foot",
		"https://www.zsh.org/":                              "",
		"https://gitlab.com/team/subgroup/project":          "https://gitlab.com/team/subgroup/project",
		"https://gitlab.com/a/b/-/tree/main":                "https://gitlab.com/a/b",
		"https://gitlab.com/a/b.git/":                       "https://gitlab.com/a/b",
		"https://gitlab.com/onlygroup":                      "",
	} {
		if got := ForgeRepository(url); got != want {
			t.Errorf("ForgeRepository(%q) = %q", url, got)
		}
	}
}
