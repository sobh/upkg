// Package popularity downloads how popular packages are, from pkgstats
// (Arch), popcon (Debian), and the AUR's dump, and indexes every package a
// system can install with its popularity, rank, why it is out of date, and
// its links. Its files are the shell version's, so that both can share a
// cache.
package popularity

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/web"
)

// The sources.
const (
	PkgstatsURL = "https://pkgstats.archlinux.de/api/packages"
	PopconURL   = "https://popcon.debian.org/by_inst.gz"
	AURDumpURL  = "https://aur.archlinux.org/packages-meta-v1.json.gz"
)

// Days is how often the sources are downloaded again; AURHours how often
// the AUR's dump is, as search reads it.
const (
	Days     = 7
	AURHours = 20
)

// AURFields are the fields of an aur.tsv line: name, votes, popularity,
// version, flagged, homepage, and description. An older upkg wrote the
// first six alone.
const AURFields = 7

// Client downloads the sources.
type Client struct{ HTTP *http.Client }

// New returns a client.
func New() *Client { return &Client{HTTP: web.Slow} }

func (c *Client) get(address string) (io.ReadCloser, error) {
	body, _, err := web.Open(c.HTTP, address)
	return body, err
}

// FetchPkgstats writes pkgstats.tsv: each Arch package's name, and its
// share of the systems pkgstats counts.
func (c *Client) FetchPkgstats(dir string) error {
	var out strings.Builder
	for offset, total := 0, 1; offset < total; offset += 10000 {
		body, err := c.get(fmt.Sprintf("%s?limit=10000&offset=%d", PkgstatsURL, offset))
		if err != nil {
			return err
		}
		var page struct {
			Total    int `json:"total"`
			Packages []struct {
				Name       string      `json:"name"`
				Count      int         `json:"count"`
				Popularity json.Number `json:"popularity"`
			} `json:"packagePopularities"`
		}
		err = json.NewDecoder(body).Decode(&page)
		body.Close()
		if err != nil {
			return err
		}
		total = page.Total
		for _, p := range page.Packages {
			if p.Count > 0 {
				fmt.Fprintf(&out, "%s\t%s\n", p.Name, p.Popularity)
			}
		}
	}
	if out.Len() == 0 {
		return fmt.Errorf("pkgstats: no packages")
	}
	return cache.Write(filepath.Join(dir, "pkgstats.tsv"), []byte(out.String()))
}

// FetchPopcon writes popcon.tsv: first, after a tab, the systems that
// report, dpkg's installs, as every system has dpkg; then each Debian
// package's name, its installs, and its regular users.
func (c *Client) FetchPopcon(dir string) error {
	body, err := c.get(PopconURL)
	if err != nil {
		return err
	}
	defer body.Close()
	reader, err := web.Gunzip(body)
	if err != nil {
		return err
	}
	var out strings.Builder
	total := ""
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || line[0] < '0' || line[0] > '9' {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 || f[1] == "Total" {
			continue
		}
		fmt.Fprintf(&out, "%s\t%s\t%s\n", f[1], f[2], f[3])
		if f[1] == "dpkg" {
			total = f[2]
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if out.Len() == 0 || total == "" {
		return fmt.Errorf("popcon: no packages")
	}
	return cache.Write(filepath.Join(dir, "popcon.tsv"), []byte("\t"+total+"\n"+out.String()))
}

// FetchAUR writes aur.tsv: each AUR package's name, votes, popularity,
// version, "flagged" when flagged out of date, homepage, and description,
// from the AUR's dump, which holds a package a line.
func (c *Client) FetchAUR(dir string) error {
	body, err := c.get(AURDumpURL)
	if err != nil {
		return err
	}
	defer body.Close()
	reader, err := web.Gunzip(body)
	if err != nil {
		return err
	}
	var out strings.Builder
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<20), 1<<24)
	for scanner.Scan() {
		line := strings.TrimSuffix(strings.TrimSpace(scanner.Text()), ",")
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var p struct {
			Name       string      `json:"Name"`
			NumVotes   int         `json:"NumVotes"`
			Popularity json.Number `json:"Popularity"`
			Version    string      `json:"Version"`
			OutOfDate  *int64      `json:"OutOfDate"`
			URL        string      `json:"URL"`
			// Description is null for some packages: empty then.
			Description string `json:"Description"`
		}
		if json.Unmarshal([]byte(line), &p) != nil || p.Name == "" {
			continue
		}
		flagged := ""
		if p.OutOfDate != nil {
			flagged = "flagged"
		}
		popularity := p.Popularity.String()
		if popularity == "" {
			popularity = "0"
		}
		fmt.Fprintf(&out, "%s\t%d\t%s\t%s\t%s\t%s\t%s\n", p.Name, p.NumVotes, popularity,
			p.Version, flagged, clean(p.URL), clean(p.Description))
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if out.Len() == 0 {
		return fmt.Errorf("aur: no packages")
	}
	return cache.Write(filepath.Join(dir, "aur.tsv"), []byte(out.String()))
}

// clean puts text on one line, as the shell version does: tabs, newlines,
// and carriage returns become spaces.
func clean(text string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(text)
}

// HasDescriptions reports whether an aur.tsv has the AUR's descriptions:
// whether its first line has every field.
func HasDescriptions(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return false
	}
	return strings.Count(line, "\t")+1 >= AURFields
}

// Refresh downloads the sources into dir that are due, or all of them with
// force: Arch's and Debian's when older than Days, or Debian's at once
// without its total; the AUR's dump when older than AURHours, or at once
// without the descriptions. A source that fails keeps its last download,
// and is named.
func (c *Client) Refresh(dir string, force bool) (failed []string) {
	sources := map[string]func(string) error{}
	if force || !cache.Recent(filepath.Join(dir, "pkgstats.tsv"), Days) {
		sources["pkgstats"] = c.FetchPkgstats
	}
	popcon := filepath.Join(dir, "popcon.tsv")
	if force || !cache.Recent(popcon, Days) || !HasTotal(popcon) {
		sources["popcon"] = c.FetchPopcon
	}
	aur := filepath.Join(dir, "aur.tsv")
	if force || !within(aur, AURHours*time.Hour) || !HasDescriptions(aur) {
		sources["aur"] = c.FetchAUR
	}
	if len(sources) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		for name := range sources {
			failed = append(failed, name)
		}
		return failed
	}
	for name, fetch := range sources {
		if fetch(dir) != nil {
			failed = append(failed, name)
		}
	}
	return failed
}

// HasTotal reports whether a popcon.tsv starts with its total, as older
// versions' did not: they kept it in popcon.total.
func HasTotal(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	first := make([]byte, 1)
	_, err = f.Read(first)
	return err == nil && first[0] == '\t'
}

// within reports whether a file changed within a duration.
func within(file string, d time.Duration) bool {
	info, err := os.Stat(file)
	return err == nil && time.Since(info.ModTime()) < d
}

// Sources are the downloaded tables, read for indexing and ranking.
type Sources struct {
	archShare      map[string]float64
	debianInstalls map[string]float64
	total          float64
	aurVotes       map[string]string
	aurPopularity  map[string]float64
	aurFlagged     map[string]bool
	aurHome        map[string]string
	AURVersion     map[string]string
}

// Read reads the sources in a directory; missing ones are empty.
func Read(dir string) *Sources {
	s := &Sources{
		archShare: map[string]float64{}, debianInstalls: map[string]float64{},
		aurVotes: map[string]string{}, aurPopularity: map[string]float64{},
		aurFlagged: map[string]bool{}, aurHome: map[string]string{},
		AURVersion: map[string]string{},
	}
	each(filepath.Join(dir, "pkgstats.tsv"), func(f []string) {
		if len(f) >= 2 {
			s.archShare[f[0]], _ = strconv.ParseFloat(f[1], 64)
		}
	})
	each(filepath.Join(dir, "popcon.tsv"), func(f []string) {
		switch {
		case len(f) >= 2 && f[0] == "":
			s.total, _ = strconv.ParseFloat(f[1], 64)
		case len(f) >= 2:
			s.debianInstalls[f[0]], _ = strconv.ParseFloat(f[1], 64)
		}
	})
	if data, err := os.ReadFile(filepath.Join(dir, "popcon.total")); err == nil && s.total == 0 {
		s.total, _ = strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	}
	each(filepath.Join(dir, "aur.tsv"), func(f []string) {
		if len(f) < 3 {
			return
		}
		s.aurVotes[f[0]] = f[1]
		s.aurPopularity[f[0]], _ = strconv.ParseFloat(f[2], 64)
		if len(f) > 3 {
			s.AURVersion[f[0]] = f[3]
		}
		if len(f) > 4 && f[4] != "" {
			s.aurFlagged[f[0]] = true
		}
		if len(f) > 5 && f[5] != "" {
			s.aurHome[f[0]] = f[5]
		}
	})
	return s
}

// Empty reports whether no source was downloaded.
func (s *Sources) Empty() bool {
	return len(s.archShare) == 0 && len(s.debianInstalls) == 0 && len(s.aurVotes) == 0
}

func each(file string, line func([]string)) {
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		line(strings.Split(scanner.Text(), "\t"))
	}
}

// Scale returns a share of systems, in percent, as a rank from 0 to 100:
// 20 more for each tenfold share, 100 for all of them, 0 for a hundred
// thousandth.
func Scale(share float64) float64 {
	if share <= 0 {
		return 0
	}
	return math.Max(0, math.Min(100, 20*(math.Log10(share)+3)))
}

// Names are a package's names on Arch, Debian, and the AUR.
type Names struct{ Arch, Debian, AUR string }

// Popularity returns a package's popularity fields: arch_installs,
// debian_installs, aur_votes, aur_popularity, and rank. The rank averages
// Arch's and Debian's shares on Scale; without either, it takes the AUR's
// popularity on the same scale.
func (s *Sources) Popularity(n Names) (fields [4]string, rank string) {
	sum, shares := 0.0, 0
	if share, ok := s.archShare[n.Arch]; ok {
		fields[0] = fmt.Sprintf("%.2f%%", share)
		sum += Scale(share)
		shares++
	}
	if installs, ok := s.debianInstalls[n.Debian]; ok && s.total > 0 {
		share := installs * 100 / s.total
		fields[1] = fmt.Sprintf("%.2f%%", share)
		sum += Scale(share)
		shares++
	}
	if votes, ok := s.aurVotes[n.AUR]; ok {
		fields[2] = votes
		fields[3] = fmt.Sprintf("%.2f", s.aurPopularity[n.AUR])
	}
	switch {
	case shares > 0:
		rank = strconv.Itoa(int(sum/float64(shares) + 0.5))
	case fields[2] != "":
		rank = strconv.Itoa(int(Scale(s.aurPopularity[n.AUR]) + 0.5))
	}
	return fields, rank
}

// Homepage is a package's page on its repository's site, where only the
// package manager knows it, and its homepage.
type Homepage struct{ Page, Home string }

var (
	forge = regexp.MustCompile(`^https?://(github\.com|codeberg\.org|git\.sr\.ht)/[^/]+/[^/#?]+`)
	// GitLab nests projects in groups, and starts its pages with /-/.
	gitlabForge = regexp.MustCompile(`^https?://gitlab\.com/[^/#?]+/[^#?]+`)
	gitlabPage  = regexp.MustCompile(`/-(/.*)?$`)
)

// ForgeRepository returns the repository a url on a forge names, or "".
func ForgeRepository(url string) string {
	if repo := gitlabForge.FindString(url); repo != "" {
		repo = gitlabPage.ReplaceAllString(repo, "")
		return strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git")
	}
	return strings.TrimSuffix(forge.FindString(url), ".git")
}

// Fields returns the popularity of a system's packages, by name: its
// arch_installs, debian_installs, aur_votes, aur_popularity, stars, rank,
// why it is out of date, and its homepage, source repository, and page. A
// name maps to Arch's, Debian's, and the AUR's through the catalog, else
// as it is, with python- on Arch for python3- elsewhere; the catalog's
// stars, homepage, and repository win.
func Fields(system string, cat output.Table, names []string, behind map[string]bool,
	homepages map[string]Homepage, s *Sources) map[string][]string {
	type entry struct {
		names            Names
		stars, url, repo string
	}
	mapped := map[string]entry{}
	for _, row := range cat.Rows {
		arch := cat.Get(row, "arch")
		if arch == "" {
			arch = cat.Get(row, "aur")
		}
		e := entry{
			names: Names{first(arch), first(cat.Get(row, "debian")), first(cat.Get(row, "aur"))},
			stars: cat.Get(row, "stars"), url: cat.Get(row, "url"), repo: cat.Get(row, "repo"),
		}
		for _, name := range strings.Fields(cat.Get(row, system)) {
			if _, seen := mapped[name]; !seen {
				mapped[name] = e
			}
		}
	}
	all := make(map[string][]string, len(names))
	for _, name := range names {
		e, inCatalog := mapped[name]
		if !inCatalog {
			e.names = Names{name, name, name}
			if system != "arch" {
				if rest, ok := strings.CutPrefix(name, "python3-"); ok {
					e.names.Arch = "python-" + rest
				}
			} else if rest, ok := strings.CutPrefix(name, "python-"); ok {
				e.names.Debian = "python3-" + rest
			}
		}
		if e.names.AUR == "" {
			e.names.AUR = e.names.Arch
		}
		fields, rank := s.Popularity(e.names)
		outdated := ""
		if s.aurFlagged[e.names.AUR] {
			outdated = "flagged"
		}
		if behind[name] {
			if outdated != "" {
				outdated += ","
			}
			outdated += "upstream"
		}
		home := homepages[name]
		url := e.url
		if url == "" {
			url = home.Home
		}
		if url == "" {
			url = s.aurHome[e.names.AUR]
		}
		source := e.repo
		if source == "" {
			source = ForgeRepository(url)
		}
		if source == "" {
			source = ForgeRepository(home.Home)
		}
		all[name] = []string{fields[0], fields[1], fields[2], fields[3], e.stars, rank, outdated,
			url, source, home.Page}
	}
	return all
}

func first(cell string) string {
	if f := strings.Fields(cell); len(f) > 0 {
		return f[0]
	}
	return ""
}
