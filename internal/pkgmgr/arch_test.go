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

func recorded(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParsePacmanSearch(t *testing.T) {
	records := parsePacmanSearch(recorded(t, "arch/search.txt"))
	if len(records) != 7 {
		t.Fatalf("%d records: %v", len(records), records)
	}
	first := strings.Join(records[0], "|")
	if first != "zsh-autocomplete|26.08.04-1|extra|no|Real-time type-ahead completion for Zsh" {
		t.Errorf("first = %s", first)
	}
	if records[1][3] != "yes" {
		t.Errorf("zsh-autosuggestions not installed: %v", records[1])
	}
}

func TestParsePacmanInfo(t *testing.T) {
	records := parsePacmanInfo(recorded(t, "arch/info.txt"))
	if len(records) != 2 {
		t.Fatalf("%d records", len(records))
	}
	rg, git := records[0], records[1]
	if strings.Join(rg[:3], "|") != "ripgrep|16.0.0-1|extra" || rg[6] != "glibc libgcc pcre2" ||
		rg[3] != "4387379" || rg[5] != "https://github.com/BurntSushi/ripgrep" {
		t.Errorf("ripgrep = %q", rg)
	}
	if git[0] != "git" || !strings.Contains(git[6], "perl-error") {
		t.Errorf("git = %q", git)
	}
}

func TestOwner(t *testing.T) {
	m := pacmanOwner.FindStringSubmatch(strings.TrimSpace(recorded(t, "arch/owner.txt")))
	if m == nil || m[1] != "/usr/bin/ls" || m[2] != "coreutils" {
		t.Errorf("owner = %q", m)
	}
}

func TestBytesOf(t *testing.T) {
	for size, want := range map[string]string{
		"4284.55 KiB": "4387379", "8657KB": "8864768", "74MB": "77594624",
		"0B": "", "6200B": "6200", "6200": "6200", "1.2 GiB": "1288490189", "": "",
	} {
		if got := bytesOf(size); got != want {
			t.Errorf("bytesOf(%q) = %q, want %q", size, got, want)
		}
	}
}

func TestPopularity(t *testing.T) {
	for p, want := range map[float64]string{2.559136: "2.56", 0: "0", 1.5: "1.5", 0.004: "0", 12.345: "12.35"} {
		if got := aurPopularity(p); got != want {
			t.Errorf("aurPopularity(%v) = %q, want %q", p, got, want)
		}
	}
}

// The AUR's dump as catalog sync keeps it, aur.tsv: name, votes,
// popularity, version, flagged, homepage, and description; aurIndex makes
// it the index's AUR lines.
const dump = "yay-bin\t372\t2.559136\t13.1.0-1\t\thttps://github.com/Jguer/yay\tYet another yogurt. Pacman wrapper and AUR helper.\n" +
	"yay-git\t100\t0.5\t13.1.0.r1-1\tflagged\thttps://github.com/Jguer/yay\tAn AUR helper (git)\n" +
	"paru\t500\t9.1\t2.0-1\t\thttps://github.com/Morganamilo/paru\tFeature packed AUR HELPER\n" +
	"helper-in-url\t1\t0\t1-1\t\thttps://example.org/aur-helper\tNothing to see\n" +
	"aa\t1\t0.5\t1-1\t\t\tTies sort by name: aur helper\n"

// aurIndex writes the dump's packages into a cache's index, as the AUR's
// lines, with their votes, popularity, and flags.
func aurIndex(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	var rows [][]string
	for _, line := range lines(dump) {
		f := strings.Split(line, "\t")
		row := make([]string, index.Fields)
		row[index.Name], row[index.Version], row[index.Repository] = f[0], f[3], "aur"
		row[index.URL], row[index.Description] = f[5], f[6]
		row[index.AURVotes], row[index.AURPopularity], row[index.Outdated] = f[1], f[2], f[4]
		rows = append(rows, row)
	}
	if err := index.Write(cache, rows, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestSearchIndexAUR(t *testing.T) {
	b := &arch{env: Env{Cache: aurIndex(t)}}
	found, ok := b.searchIndexAUR("AUR-HELPER")
	if !ok || len(found) != 0 {
		t.Errorf("only in a homepage: %v, %v", found, ok)
	}
	found, ok = b.searchIndexAUR("Aur")
	var names []string
	for _, p := range found {
		names = append(names, p.Name)
	}
	// Most popular first; the homepage alone does not match.
	if !ok || strings.Join(names, " ") != "paru yay-bin aa yay-git" {
		t.Fatalf("found %v, %v", names, ok)
	}
	if p := found[3]; p.Version != "13.1.0.r1-1" || p.NumVotes != 100 || flagged(p) != "flagged" ||
		aurPopularity(p.Popularity) != "0.5" || p.Description != "An AUR helper (git)" {
		t.Errorf("yay-git = %+v", p)
	}
	if found, ok = b.searchIndexAUR("yay-"); !ok || len(found) != 2 {
		t.Errorf("by name: %v", found)
	}
	// Not a term the AUR takes: none from the AUR.
	if found, ok = b.searchIndexAUR("^yay"); !ok || found != nil {
		t.Errorf("a regular expression: %v, %v", found, ok)
	}
	// Without an index, or without the AUR's lines in it: the AUR's API
	// is asked instead.
	if _, ok = (&arch{env: Env{Cache: t.TempDir()}}).searchIndexAUR("yay"); ok {
		t.Error("searched a missing index")
	}
	cache := t.TempDir()
	row := make([]string, index.Fields)
	row[index.Name], row[index.Version], row[index.Repository] = "bash", "5.3-1", "core"
	index.Write(cache, [][]string{row}, nil, time.Now())
	if _, ok = (&arch{env: Env{Cache: cache}}).searchIndexAUR("yay"); ok {
		t.Error("searched an index without the AUR's lines")
	}
}

// stubs puts scripts on PATH in place of commands.
func stubs(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

// vercmpStub orders versions as sort -V does, enough for the tests.
const vercmpStub = `[ "$1" = "$2" ] && { echo 0; exit; }
[ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n 1)" = "$1" ] && echo -1 || echo 1
`

// Search's and info's versions are the newest: pacman -Q alone gives the
// installed ones to compare.
func TestNewerThanInstalled(t *testing.T) {
	stubs(t, map[string]string{
		"pacman": `[ "$1 $2" = "-Q --" ] || exit 2
shift 2
for name; do
	case $name in
	ripgrep) echo "ripgrep 15.0.0-1" ;;
	git) echo "git 2.50.0-1" ;;
	yay-bin) echo "yay-bin 13.2.0-1" ;;
	*) echo "error: package '$name' was not found" >&2; status=1 ;;
	esac
done
exit $status
`,
		"vercmp": vercmpStub,
	})
	b := &arch{env: Env{LookPath: exec.LookPath}}
	got := b.NewerThanInstalled(map[string]string{
		"ripgrep": "16.0.0-1", "git": "2.50.0-1", "yay-bin": "13.1.0-1", "bat": "1.0-1",
	})
	if strings.Join(got, " ") != "ripgrep" {
		t.Errorf("upgradable: %v", got)
	}
}

// The foreign packages are compared with the index's AUR lines.
func TestAURUpgradable(t *testing.T) {
	stubs(t, map[string]string{"vercmp": vercmpStub})
	b := &arch{env: Env{LookPath: exec.LookPath, Cache: aurIndex(t)}}
	got := b.aurUpgradable(map[string]string{"yay-bin": "13.0.0-1", "paru": "2.0-1", "aa": "2-1"})
	if strings.Join(got, " ") != "yay-bin" {
		t.Errorf("upgradable: %v", got)
	}
}
