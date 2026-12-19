package pkgmgr

import (
	"os"
	"strings"
	"testing"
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
		!strings.HasSuffix(rg[3], " MiB") || rg[5] != "https://github.com/BurntSushi/ripgrep" {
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

func TestMiB(t *testing.T) {
	for size, want := range map[string]string{
		"4284.55 KiB": "4.18 MiB", "8657KB": "8.45 MiB", "74MB": "74.00 MiB",
		"0B": "", "6200B": "0.01 MiB", "1.2 GiB": "1228.80 MiB", "": "",
	} {
		if got := mib(size); got != want {
			t.Errorf("mib(%q) = %q, want %q", size, got, want)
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
