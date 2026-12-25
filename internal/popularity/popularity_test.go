package popularity

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
		"popcon.tsv":   "\t299082\nripgrep\t15069\t5192\ndpkg\t299082\t273711\npython3-requests\t100000\t1\n",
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

func TestFields(t *testing.T) {
	_, s := sources(t)
	cat := output.Table{
		Fields: []string{"id", "url", "repo", "stars", "arch", "aur", "debian"},
		Rows:   [][]string{{"rg", "", "https://github.com/BurntSushi/ripgrep", "71144", "ripgrep", "", "ripgrep"}},
	}
	homepages := map[string]Homepage{
		"ripgrep":         {Page: "https://archlinux.org/packages/extra/x86_64/ripgrep/", Home: "https://example.org"},
		"python-requests": {Home: "https://github.com/psf/requests.git"},
	}
	names := []string{"ripgrep", "yay-bin", "python-requests", "old"}
	all := Fields("arch", cat, names, map[string]bool{"ripgrep": true}, homepages, s)
	var lines []string
	for _, name := range names {
		lines = append(lines, name+"\t"+strings.Join(all[name], "\t"))
	}
	data := strings.Join(lines, "\n")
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

// fakeSources answers the sources' requests from a map of URLs, without
// the query, to bodies, failing the others, and counts them.
type fakeSources struct {
	mu     sync.Mutex
	bodies map[string]string
	asked  map[string]int
}

func (f *fakeSources) RoundTrip(r *http.Request) (*http.Response, error) {
	address := r.URL.Scheme + "://" + r.URL.Host + r.URL.Path
	f.mu.Lock()
	f.asked[address]++
	f.mu.Unlock()
	body, ok := f.bodies[address]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status),
		Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func fakeClient(bodies map[string]string) (*Client, *fakeSources) {
	f := &fakeSources{bodies: bodies, asked: map[string]int{}}
	return &Client{HTTP: &http.Client{Transport: f}}, f
}

// The AUR's dump, a package a line, as aur.archlinux.org writes it.
const aurDump = `[
{"ID":1,"Name":"yay-bin","PackageBaseID":1,"PackageBase":"yay-bin","Version":"13.1.0-1","Description":"Yet another yogurt. Pacman wrapper and AUR helper written in go. Pre-compiled.","URL":"https:\/\/github.com\/Jguer\/yay","NumVotes":372,"Popularity":2.559136,"OutOfDate":null,"Maintainer":"x","Submitter":"x","FirstSubmitted":1,"LastModified":2,"URLPath":"\/cgit\/aur.git\/snapshot\/yay-bin.tar.gz"},
{"ID":2,"Name":"odd","Version":"1-1","Description":"Tabs\tand\nlines, \"quotes\", a \\ and a \/","URL":null,"NumVotes":0,"Popularity":0.0,"OutOfDate":1700000000},
{"ID":3,"Name":"bare","Version":"2-1","Description":null,"URL":"https://example.org","NumVotes":1,"Popularity":0,"OutOfDate":null}
]
`

// FetchAUR writes the shell version's aur.tsv: seven fields, the
// description on one line and unescaped.
func TestFetchAUR(t *testing.T) {
	dir := t.TempDir()
	client, _ := fakeClient(map[string]string{AURDumpURL: aurDump})
	if err := client.FetchAUR(dir); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "aur.tsv"))
	want := "yay-bin\t372\t2.559136\t13.1.0-1\t\thttps://github.com/Jguer/yay\t" +
		"Yet another yogurt. Pacman wrapper and AUR helper written in go. Pre-compiled.\n" +
		"odd\t0\t0.0\t1-1\tflagged\t\tTabs and lines, \"quotes\", a \\ and a /\n" +
		"bare\t1\t0\t2-1\t\thttps://example.org\t\n"
	if string(data) != want {
		t.Errorf("aur.tsv:\n got %q\nwant %q", data, want)
	}
	if !HasDescriptions(filepath.Join(dir, "aur.tsv")) {
		t.Error("no descriptions in the aur.tsv just written")
	}
	s := Read(dir)
	if s.AURVersion["yay-bin"] != "13.1.0-1" || !s.aurFlagged["odd"] || s.aurHome["bare"] != "https://example.org" {
		t.Errorf("read back: %v %v %v", s.AURVersion, s.aurFlagged, s.aurHome)
	}
}

func TestHasDescriptions(t *testing.T) {
	dir := t.TempDir()
	for text, want := range map[string]bool{
		"a\t1\t0.1\t1-1\t\thttps://a\tA package\nb\t1\n": true,
		// An empty description is a field all the same.
		"a\t1\t0.1\t1-1\t\t\t\n": true,
		// As an older upkg, and the Go version before, wrote it.
		"a\t1\t0.1\t1-1\t\thttps://a\nb\t1\t0.1\t1-1\t\t\tB\n": false,
		"": false,
	} {
		file := filepath.Join(dir, "aur.tsv")
		os.WriteFile(file, []byte(text), 0o644)
		if got := HasDescriptions(file); got != want {
			t.Errorf("HasDescriptions(%q) = %v", text, got)
		}
	}
	if HasDescriptions(filepath.Join(dir, "missing")) {
		t.Error("a missing file has descriptions")
	}
}

// Refresh downloads Arch's and Debian's sources weekly, or Debian's at
// once without its total, and the AUR's dump every AURHours or at once
// without descriptions; a source not due is left as it was.
func TestRefresh(t *testing.T) {
	old := time.Now().Add(-(AURHours + 1) * time.Hour)
	week := time.Now().Add(-8 * 24 * time.Hour)
	withTotal, withoutTotal := "\t2\na\t1\t1\n", "a\t1\t1\n"
	for _, tc := range []struct {
		name       string
		aur        string
		aurTime    time.Time
		popcon     string
		weeklyTime time.Time
		want       []string // the sources asked for
		wantFailed int
	}{
		{"fresh", "a\t1\t0\t1-1\t\t\tA\n", time.Now(), withTotal, time.Now(), nil, 0},
		{"without descriptions", "a\t1\t0\t1-1\t\t\n", time.Now(), withTotal, time.Now(), []string{AURDumpURL}, 0},
		{"old dump", "a\t1\t0\t1-1\t\t\tA\n", old, withTotal, time.Now(), []string{AURDumpURL}, 0},
		{"missing dump", "", time.Time{}, withTotal, time.Now(), []string{AURDumpURL}, 0},
		{"without total", "a\t1\t0\t1-1\t\t\tA\n", time.Now(), withoutTotal, time.Now(), []string{PopconURL}, 1},
		{"old weekly", "a\t1\t0\t1-1\t\t\tA\n", time.Now(), withTotal, week,
			[]string{PkgstatsURL, PopconURL}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			weekly := map[string]string{"pkgstats.tsv": "a\t1\n", "popcon.tsv": tc.popcon}
			for name, text := range weekly {
				file := filepath.Join(dir, name)
				os.WriteFile(file, []byte(text), 0o644)
				os.Chtimes(file, tc.weeklyTime, tc.weeklyTime)
			}
			if tc.aur != "" {
				file := filepath.Join(dir, "aur.tsv")
				os.WriteFile(file, []byte(tc.aur), 0o644)
				os.Chtimes(file, tc.aurTime, tc.aurTime)
			}
			// Only the AUR answers.
			client, f := fakeClient(map[string]string{AURDumpURL: aurDump})
			failed := client.Refresh(dir, false)
			if len(failed) != tc.wantFailed {
				t.Errorf("failed: %v", failed)
			}
			if len(f.asked) != len(tc.want) {
				t.Errorf("asked %v, want %v", f.asked, tc.want)
			}
			for _, address := range tc.want {
				if f.asked[address] == 0 {
					t.Errorf("did not ask %s: %v", address, f.asked)
				}
			}
			if f.asked[AURDumpURL] > 0 && !HasDescriptions(filepath.Join(dir, "aur.tsv")) {
				t.Error("aur.tsv not downloaded again")
			}
			// A failed source keeps its last download.
			for name, text := range weekly {
				if data, _ := os.ReadFile(filepath.Join(dir, name)); string(data) != text {
					t.Errorf("%s changed: %q", name, data)
				}
			}
		})
	}
}

// popcon.tsv starts with the total, dpkg's installs; an older version's
// popcon.total stands in for it.
func TestRefreshAll(t *testing.T) {
	dir := t.TempDir()
	client, _ := fakeClient(map[string]string{
		PkgstatsURL: `{"total":1,"packagePopularities":[{"name":"ripgrep","count":2,"popularity":79.79}]}`,
		PopconURL:   "1     dpkg      299082 273711 1 1\n2     ripgrep   15069  5192   1 1\n",
		AURDumpURL:  aurDump,
	})
	if failed := client.Refresh(dir, true); len(failed) > 0 {
		t.Fatalf("failed: %v", failed)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "popcon.tsv"))
	if !strings.HasPrefix(string(data), "\t299082\n") || Read(dir).total != 299082 {
		t.Errorf("popcon.tsv: %q", data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Errorf("files: %v", entries)
	}
	old := t.TempDir()
	os.WriteFile(filepath.Join(old, "popcon.tsv"), []byte("ripgrep\t1\t1\n"), 0o644)
	os.WriteFile(filepath.Join(old, "popcon.total"), []byte("4\n"), 0o644)
	if HasTotal(filepath.Join(old, "popcon.tsv")) || Read(old).total != 4 {
		t.Error("an older version's popcon.total")
	}
}
