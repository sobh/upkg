package pkgmgr

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/popularity"
)

// testdata/arch/snapshot/si.txt is pacman -Si's output for a few packages,
// recorded with COLUMNS=0, and three made up: spaced, with doubled spaces,
// versioned provides, and groups; and bash again in a later repository.
const siFixture = "arch/snapshot/si.txt"

// pacmanStubs stands in for pacman -Si, with the recorded output, and
// pacman-conf.
func pacmanStubs(t *testing.T) {
	t.Helper()
	si, _ := filepath.Abs(filepath.Join("testdata", siFixture))
	stubs(t, map[string]string{
		"pacman": `[ "$*" = -Si ] || exit 1
[ "$COLUMNS" = 0 ] || exit 1
cat '` + si + `'
`,
		"pacman-conf": `case $1 in
DBPath) echo /var/lib/pacman/ ;;
-l) printf 'core\nextra\n' ;;
*) exit 1 ;;
esac
`,
	})
}

// The index's lines are pacman -Si's packages, every repository's, then
// the AUR's from its dump; the package lists are pacman.conf and the sync
// databases.
func TestIndexRows(t *testing.T) {
	pacmanStubs(t)
	t.Setenv("COLUMNS", "40")
	cache := t.TempDir()
	os.MkdirAll(filepath.Join(cache, "sources", "popularity"), 0o755)
	os.WriteFile(filepath.Join(cache, "sources", "popularity", "aur.tsv"), []byte(dump), 0o644)
	rows, dbs, err := (&arch{env: Env{Cache: cache}}).IndexRows()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(dbs, " "); got != "/etc/pacman.conf /var/lib/pacman/sync/core.db /var/lib/pacman/sync/extra.db" {
		t.Errorf("dbs: %s", got)
	}
	byName := map[string][]string{}
	var repositories []string
	for _, row := range rows {
		if len(row) != index.Fields {
			t.Fatalf("%s: %d fields", row[0], len(row))
		}
		if _, seen := byName[row[0]]; !seen {
			byName[row[0]] = row
		}
		if row[0] == "bash" {
			repositories = append(repositories, row[index.Repository])
		}
	}
	if strings.Join(repositories, " ") != "core extra" {
		t.Errorf("bash's repositories: %v", repositories)
	}
	spaced := byName["spaced"]
	if spaced[index.Description] != "Two  spaces  between  words, and a [bracket] (paren)" ||
		spaced[index.Provides] != "spaced-tool libspaced.so" || spaced[index.Groups] != "grp-a grp-b" {
		t.Errorf("spaced: %q", spaced)
	}
	if yay := byName["yay-bin"]; yay == nil || yay[index.Repository] != "aur" ||
		yay[index.URL] != "https://github.com/Jguer/yay" {
		t.Errorf("yay-bin: %q", yay)
	}
}

// Without packages, as when pacman fails, there are no lines.
func TestIndexRowsFails(t *testing.T) {
	stubs(t, map[string]string{"pacman": "exit 1\n", "pacman-conf": "exit 1\n"})
	if _, _, err := (&arch{env: Env{Cache: t.TempDir()}}).IndexRows(); err == nil {
		t.Error("no error")
	}
}

// indexCache writes an index from the recorded packages and the AUR's dump
// into a cache, its package lists made up and older; it returns the cache
// and the sync database.
func indexCache(t *testing.T) (cache, db string) {
	t.Helper()
	cache = t.TempDir()
	os.MkdirAll(filepath.Join(cache, "sources", "popularity"), 0o755)
	os.WriteFile(filepath.Join(cache, "sources", "popularity", "aur.tsv"), []byte(dump), 0o644)
	pacmanStubs(t)
	rows, _, err := (&arch{env: Env{Cache: cache}}).IndexRows()
	if err != nil {
		t.Fatal(err)
	}
	conf, db := filepath.Join(cache, "pacman.conf"), filepath.Join(cache, "core.db")
	old := time.Now().Add(-time.Hour)
	for _, file := range []string{conf, db} {
		os.WriteFile(file, []byte("x"), 0o644)
		os.Chtimes(file, old, old)
	}
	if err := index.Write(cache, rows, []string{conf, db}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return cache, db
}

// While a sync database is newer than the index, pacman answers.
func TestStaleIndex(t *testing.T) {
	cache, db := indexCache(t)
	future := time.Now().Add(time.Minute)
	os.Chtimes(db, future, future)
	stubs(t, map[string]string{"pacman": `[ "$1" = -Si ] && printf 'Repository      : core\nName            : bash\nVersion         : 1-1\n\n'`})
	b := &arch{env: Env{Cache: cache, LookPath: exec.LookPath}, aur: newAUR()}
	if records, _ := b.Info([]string{"bash"}); len(records) != 1 || records[0][1] != "1-1" {
		t.Errorf("info from a stale index: %v", records)
	}
}

// search, info, versions, and the lookups read the index, and ask pacman
// only for the installed packages.
func TestReadIndex(t *testing.T) {
	cache, _ := indexCache(t)
	asked := filepath.Join(t.TempDir(), "asked")
	stubs(t, map[string]string{
		"pacman": `case $1 in
-Qq) printf 'bash\nripgrep\n' ;;
-Q) shift 2; for name; do case $name in
	bash) echo "bash 5.3.19-1" ;;
	ripgrep) echo "ripgrep 16.0.0-1" ;;
	esac; done ;;
*) echo "$*" >>'` + asked + `'; exit 1 ;;
esac
`,
		"vercmp": vercmpStub,
	})
	b := &arch{env: Env{Cache: cache, LookPath: exec.LookPath}, aur: newAUR()}

	searches := map[string]string{
		// Every repository's, as pacman -Ss.
		"^BASH$": "bash|5.3.20-1|core|yes|The GNU Bourne Again shell\n" +
			"bash|9.9-1|extra|yes|A newer bash in a later repository, which info skips",
		// The description as pacman prints it.
		"spaces  between": "spaced|1.0-1|extra|no|Two  spaces  between  words, and a [bracket] (paren)",
		// A provide, without its version, and a group.
		"^x-server$":      "xorg-server|26.1.0-4|extra|no|Xorg X server",
		"^libspaced.so$":  "spaced|1.0-1|extra|no|Two  spaces  between  words, and a [bracket] (paren)",
		"grp-b":           "spaced|1.0-1|extra|no|Two  spaces  between  words, and a [bracket] (paren)",
		"^python3":        "python|3.14.10-1|core|no|The Python programming language",
		"\\[bracket\\]":   "spaced|1.0-1|extra|no|Two  spaces  between  words, and a [bracket] (paren)",
		"usability of ag": "ripgrep|16.0.0-1|extra|yes|A search tool that combines the usability of ag with the raw speed of grep",
	}
	for term, want := range searches {
		records, err := b.Search(term)
		var got []string
		for _, r := range records {
			if r[2] != "aur" {
				got = append(got, strings.Join(r, "|"))
			}
		}
		if err != nil || strings.Join(got, "\n") != want {
			t.Errorf("search %q: %v\n%s", term, err, strings.Join(got, "\n"))
		}
	}
	if records, err := b.Search("^26\\.1"); len(records) != 0 || err != Status(1) {
		t.Errorf("search for a version: %v, %v", records, err)
	}

	// The first repository's, in the order asked for, once each, as
	// pacman -Si prints them.
	records, err := b.Info([]string{"spaced", "bash", "ripgrep", "spaced"})
	if err != nil {
		t.Fatal(err)
	}
	fromPacman := map[string][]string{}
	for _, r := range parsePacmanInfo(recorded(t, siFixture)) {
		if _, ok := fromPacman[r[0]]; !ok {
			fromPacman[r[0]] = r
		}
	}
	var names []string
	for _, r := range records {
		names = append(names, r[0])
		if strings.Join(r, "|") != strings.Join(fromPacman[r[0]], "|") {
			t.Errorf("info %s:\n%q\nfrom pacman:\n%q", r[0], r, fromPacman[r[0]])
		}
	}
	if strings.Join(names, " ") != "spaced bash ripgrep" {
		t.Errorf("info: %v", names)
	}

	if !b.Has("mesa") || b.Has("nothing") {
		t.Error("Has")
	}
	if got := b.UpgradableOf([]string{"bash", "ripgrep"}); strings.Join(got, " ") != "bash" {
		t.Errorf("upgradable: %v", got)
	}
	if data, err := os.ReadFile(asked); err == nil {
		t.Errorf("pacman asked: %s", data)
	}
}

// pacman wraps its descriptions to an exported COLUMNS, even into a pipe:
// its queries run with COLUMNS=0.
func TestPacmanColumns(t *testing.T) {
	stubs(t, map[string]string{"pacman": `echo "$COLUMNS"` + "\n", "other": `echo "$COLUMNS"` + "\n"})
	t.Setenv("COLUMNS", "40")
	if out, _ := quiet("pacman", "-Si"); out != "0\n" {
		t.Errorf("pacman: COLUMNS=%q", out)
	}
	if out, _ := query("pacman", "-Ss", "x"); out != "0\n" {
		t.Errorf("pacman: COLUMNS=%q", out)
	}
	if out, _ := quiet("other"); out != "40\n" {
		t.Errorf("other: COLUMNS=%q", out)
	}
}

func TestIndexHomepages(t *testing.T) {
	cache, _ := indexCache(t)
	// pacman answers only what neither file has.
	asked := filepath.Join(t.TempDir(), "asked")
	stubs(t, map[string]string{
		"pacman": `echo "$*" >>'` + asked + `'
printf 'Repository : extra\nName : other\nArchitecture : any\nURL : https://other.example\n'
`,
	})
	b := &arch{env: Env{Cache: cache, LookPath: exec.LookPath}, aur: newAUR()}
	pages := b.Homepages([]string{"bash", "yay-bin", "other"})
	want := map[string]popularity.Homepage{
		"bash": {Page: "https://archlinux.org/packages/core/x86_64/bash/",
			Home: "https://www.gnu.org/software/bash/bash.html"},
		"yay-bin": {Home: "https://github.com/Jguer/yay"},
		"other":   {Page: "https://archlinux.org/packages/extra/any/other/", Home: "https://other.example"},
	}
	for name, page := range want {
		if pages[name] != page {
			t.Errorf("%s: %+v, want %+v", name, pages[name], page)
		}
	}
	if data, _ := os.ReadFile(asked); strings.TrimSpace(string(data)) != "-Si -- other" {
		t.Errorf("pacman was asked: %q", data)
	}
}
