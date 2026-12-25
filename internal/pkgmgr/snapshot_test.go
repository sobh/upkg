package pkgmgr

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sobh/upkg/internal/popularity"
)

// testdata/arch/snapshot/si.txt is pacman -Si's output for a few packages,
// recorded with COLUMNS=0, and three made up: spaced, with doubled spaces,
// versioned provides, and groups; and bash again in a later repository.
// pacman.tsv, pacman.values, pacman.rows, and pacman.tsv.dbs are what the
// shell upkg's catalog snapshot wrote from it, with stubs of pacman and
// pacman-conf as in TestWritePacmanSnapshot.
const snapshotFixture = "testdata/arch/snapshot"

var snapshotFiles = []string{"pacman.tsv", "pacman.values", "pacman.rows", "pacman.tsv.dbs"}

// pacmanStubs stands in for pacman -Si, with the recorded output, and
// pacman-conf.
func pacmanStubs(t *testing.T) {
	t.Helper()
	si, _ := filepath.Abs(filepath.Join(snapshotFixture, "si.txt"))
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

// The snapshot Go writes is the recorded one, byte for byte: the shell's,
// but for the sizes, in bytes.
func TestWritePacmanSnapshot(t *testing.T) {
	pacmanStubs(t)
	t.Setenv("COLUMNS", "40")
	dir := filepath.Join(t.TempDir(), "snapshot")
	before := time.Now().Add(-time.Second)
	if err := WritePacmanSnapshot(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range snapshotFiles {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if want := recorded(t, "arch/snapshot/"+name); string(got) != want {
			t.Errorf("%s differs from the recorded one:\n--- got\n%s--- want\n%s", name, got, want)
		}
		if info, _ := os.Stat(filepath.Join(dir, name)); info.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode %v", name, info.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != len(snapshotFiles) {
		t.Errorf("left behind: %v", entries)
	}
	// Dated when it started reading.
	if info, _ := os.Stat(filepath.Join(dir, "pacman.tsv")); info.ModTime().Before(before) ||
		info.ModTime().After(time.Now()) {
		t.Errorf("dated %v", info.ModTime())
	}
}

// Without packages, as when pacman fails, nothing is written.
func TestWritePacmanSnapshotFails(t *testing.T) {
	stubs(t, map[string]string{"pacman": "exit 1\n", "pacman-conf": "exit 1\n"})
	dir := filepath.Join(t.TempDir(), "snapshot")
	if err := WritePacmanSnapshot(dir); err == nil {
		t.Error("no error")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

// snapshotCache copies the shell's snapshot into a cache, its pacman.conf
// and sync database made up and older; it returns the cache and their
// paths.
func snapshotCache(t *testing.T) (cache, conf, db string) {
	t.Helper()
	cache = t.TempDir()
	conf, db = filepath.Join(cache, "pacman.conf"), filepath.Join(cache, "core.db")
	dir := SnapshotDir(cache)
	os.MkdirAll(dir, 0o755)
	for _, name := range snapshotFiles[:3] {
		os.WriteFile(filepath.Join(dir, name), []byte(recorded(t, "arch/snapshot/"+name)), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "pacman.tsv.dbs"), []byte(conf+"\n"+db+"\n"), 0o644)
	old := time.Now().Add(-time.Hour)
	for _, file := range []string{conf, db} {
		os.WriteFile(file, []byte("x"), 0o644)
		os.Chtimes(file, old, old)
	}
	return cache, conf, db
}

// The snapshot counts while every file it lists is there and older, and
// its four files are there and not empty.
func TestReadSnapshotFreshness(t *testing.T) {
	cache, conf, db := snapshotCache(t)
	dir := SnapshotDir(cache)
	if readSnapshot(cache) == nil {
		t.Fatal("a current snapshot not read")
	}
	now := time.Now()
	future := now.Add(time.Minute)
	for _, file := range []string{db, conf} {
		os.Chtimes(file, future, future)
		if readSnapshot(cache) != nil {
			t.Errorf("read with a newer %s", filepath.Base(file))
		}
		os.Chtimes(file, now.Add(-time.Hour), now.Add(-time.Hour))
	}
	os.Rename(db, db+".gone")
	if readSnapshot(cache) != nil {
		t.Error("read with a missing database")
	}
	os.Rename(db+".gone", db)
	for _, name := range []string{"pacman.values", "pacman.rows", "pacman.tsv.dbs", "pacman.tsv"} {
		file := filepath.Join(dir, name)
		data, _ := os.ReadFile(file)
		info, _ := os.Stat(file)
		os.WriteFile(file, nil, 0o644)
		if readSnapshot(cache) != nil {
			t.Errorf("read with an empty %s", name)
		}
		os.Remove(file)
		if readSnapshot(cache) != nil {
			t.Errorf("read without %s", name)
		}
		os.WriteFile(file, data, 0o644)
		os.Chtimes(file, info.ModTime(), info.ModTime())
	}
	if readSnapshot(cache) == nil {
		t.Error("a restored snapshot not read")
	}
}

// search, info, versions, and the lookups read the shell's snapshot, and
// ask pacman only for the installed packages.
func TestReadShellSnapshot(t *testing.T) {
	cache, _, _ := snapshotCache(t)
	// The AUR's dump, so that the AUR's API is not asked.
	os.MkdirAll(filepath.Join(cache, "popularity"), 0o755)
	os.WriteFile(filepath.Join(cache, "popularity", "aur.tsv"), []byte(dump), 0o644)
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
	for _, r := range parsePacmanInfo(recorded(t, "arch/snapshot/si.txt")) {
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

func TestSnapshotHomepages(t *testing.T) {
	cache, _, _ := snapshotCache(t)
	os.MkdirAll(filepath.Join(cache, "popularity"), 0o755)
	os.WriteFile(filepath.Join(cache, "popularity", "aur.tsv"), []byte(dump), 0o644)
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
