package pkgmgr

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sobh/upkg/internal/index"
)

// rowsByName returns the rows by name, and checks each has every field.
func rowsByName(t *testing.T, rows [][]string) map[string][]string {
	t.Helper()
	byName := map[string][]string{}
	for _, row := range rows {
		if len(row) != index.Fields {
			t.Fatalf("%s: %d fields", row[0], len(row))
		}
		byName[row[0]] = row
	}
	return byName
}

// fields joins a row's name, version, repository, size, licenses, url,
// depends, description, and provides with |.
func fields(row []string) string { return strings.Join(row[:index.Groups], "|") }

// testdata/void/index has what xbps-query -Rs "" printed, and -p for each
// property, for four packages of Void's repository: a license on two
// lines, a meta package of size 0B, and several provides.
func TestParseXbpsIndex(t *testing.T) {
	outs := map[int]string{index.Name: recorded(t, "void/index/rs.txt")}
	for field, property := range xbpsProperties {
		outs[field] = recorded(t, "void/index/"+property+".txt")
	}
	byName := rowsByName(t, parseXbpsIndex(outs))
	if len(byName) != 4 {
		t.Errorf("%d packages", len(byName))
	}
	repo := "https://repo-default.voidlinux.org/current"
	for name, want := range map[string]string{
		"bat": "bat|0.27.0_1|" + repo + "|7384064|Apache-2.0 OR MIT|https://github.com/sharkdp/bat|" +
			"glibc libgcc oniguruma|Cat(1) clone with syntax highlighting and Git integration|cmd:bat",
		"zsh": "zsh|5.9.3_1|" + repo + "|8797184|MIT, GPL-3.0-or-later|https://www.zsh.org|glibc libcap ncurses-libs libpcre2|" +
			"Z SHell|cmd:zsh-5.9.3 cmd:zsh",
	} {
		if got := fields(byName[name]); got != want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, want)
		}
	}
	if got := byName["ChiPass"][index.Licenses]; got != "GPL-2.0-or-later AND CC-BY-SA-4.0 AND MIT AND CC0-1.0 "+
		"AND Apache-2.0 AND LGPL-2.1-only AND BSD-2-Clause" {
		t.Errorf("ChiPass's license: %q", got)
	}
	if got := byName["base-system"][index.Size]; got != "" {
		t.Errorf("base-system's size: %q", got)
	}
}

// testdata/debian/index/dumpavail.txt is apt-cache dumpavail's blocks for
// four packages of Debian stable, long fields left out.
func TestParseDumpavail(t *testing.T) {
	byName := rowsByName(t, parseDumpavail(recorded(t, "debian/index/dumpavail.txt")))
	for name, want := range map[string]string{
		"mawk": "mawk|1.3.4.20250131-1||299008||https://invisible-island.net/mawk/|libc6|" +
			"Pattern scanning and text processing language|awk",
		"python3": "python3|3.13.5-1||84992||https://www.python.org/|python3.13 libpython3-stdlib|" +
			"interactive high-level object-oriented language (default python3 version)|" +
			"python3-profiler python3-supported-max python3-supported-min",
	} {
		if got := fields(byName[name]); got != want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, want)
		}
	}
	if byName["bat"] == nil || byName["zsh"] == nil {
		t.Errorf("packages: %v", byName)
	}
}

// testdata/fedora/index/repoquery.txt is fedoraIndexFormat's lines for four
// packages of Fedora, the kernel a meta package of size 0, and a made-up
// i686 zsh before the system's, as multilib lists both.
func TestParseFedoraIndex(t *testing.T) {
	rows := parseFedoraIndex(recorded(t, "fedora/index/repoquery.txt"))
	if len(rows) != 4 {
		t.Errorf("%d lines", len(rows))
	}
	byName := rowsByName(t, rows)
	if got := fields(byName["zsh"]); got != "zsh|5.9.2-3.fc45|fedora|8666961|MIT-Modern-Variant AND ISC AND "+
		"GPL-2.0-only|http://zsh.sourceforge.net/||Powerful interactive shell|" {
		t.Errorf("zsh: %s", got)
	}
	if kernel := byName["kernel"]; kernel == nil || kernel[index.Size] != "" || kernel[index.Repository] != "updates" {
		t.Errorf("kernel: %q", kernel)
	}
}

// voidIndex writes the recorded packages' index into a cache, its package
// list made up and older.
func voidIndex(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	outs := map[int]string{index.Name: recorded(t, "void/index/rs.txt")}
	for field, property := range xbpsProperties {
		outs[field] = recorded(t, "void/index/"+property+".txt")
	}
	db := filepath.Join(cache, "x86_64-repodata")
	os.WriteFile(db, []byte("x"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(db, old, old)
	if err := index.Write(cache, parseXbpsIndex(outs), []string{db}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return cache
}

// On Void, search, info, the lookups, and completion read a current index:
// xbps-query is asked only about what it lacks, and which are installed.
func TestReadVoidIndex(t *testing.T) {
	cache := voidIndex(t)
	asked := filepath.Join(t.TempDir(), "asked")
	stubs(t, map[string]string{
		"xbps-query": `echo "$*" >>'` + asked + `'
case "$*" in
"-R nothing") exit 2 ;;
esac`,
		"xbps-install": "exit 0",
	})
	b := &void{env: Env{Cache: cache, LookPath: exec.LookPath}}
	records, err := b.Search("SYNTAX")
	if err != nil || len(records) != 1 || records[0][0] != "bat" || records[0][3] != "no" {
		t.Errorf("search: %v, %v", records, err)
	}
	if records, _ := b.Search("zsh-5.9"); len(records) != 1 {
		t.Errorf("search a pkgver: %v", records)
	}
	records, _ = b.Info([]string{"zsh", "bat", "zsh"})
	var names []string
	for _, r := range records {
		names = append(names, r[0])
	}
	if strings.Join(names, " ") != "zsh bat" || records[1][3] != "7384064" {
		t.Errorf("info: %v", records)
	}
	if !b.Has("bat") || b.Has("nothing") {
		t.Error("Has")
	}
	if got := strings.Join(b.AvailableWith("b"), " "); got != "base-system bat" {
		t.Errorf("available: %s", got)
	}
	if got := b.Homepages([]string{"zsh"}); got["zsh"].Home != "https://www.zsh.org" {
		t.Errorf("homepages: %v", got)
	}
	data, _ := os.ReadFile(asked)
	for _, line := range lines(string(data)) {
		// Which are installed, for search.
		if !strings.HasPrefix(line, "-l") && !strings.HasPrefix(line, "-m") {
			t.Errorf("xbps-query asked: %s", line)
		}
	}
	if _, err := b.Info([]string{"nothing"}); err == nil {
		t.Error("info of a package nowhere")
	}
}

// On Fedora, search reads the index as repoquery's glob does: names alone,
// ignoring case.
func TestFedoraIndexSearch(t *testing.T) {
	cache := t.TempDir()
	db := filepath.Join(cache, "repomd.xml")
	os.WriteFile(db, []byte("x"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(db, old, old)
	index.Write(cache, parseFedoraIndex(recorded(t, "fedora/index/repoquery.txt")), []string{db}, time.Now())
	stubs(t, map[string]string{"rpm": "echo zsh", "dnf": "exit 1"})
	b := &fedora{env: Env{Cache: cache}}
	records, err := b.Search("s")
	var got []string
	for _, r := range records {
		got = append(got, r[0]+"/"+r[3])
	}
	if err != nil || strings.Join(got, " ") != "filesystem/no zsh/yes" {
		t.Errorf("search s: %v, %v", got, err)
	}
	if records, _ := b.Search("ZS*"); len(records) != 1 {
		t.Errorf("search ignoring case: %v", records)
	}
	if records, _ := b.Search("shell"); len(records) != 0 {
		t.Errorf("search matched a summary: %v", records)
	}
}
