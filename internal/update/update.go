// Package update fills the details of package files: from the system's
// package manager, the projects' repositories on GitHub, Codeberg, and
// GitLab, and Repology. It rewrites only the lines that change.
package update

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/repology"
)

// Details are the columns update fills, in this order; Refreshed are those
// it refreshes even when they have a value.
var (
	Details   = []string{"description", "url", "repo", "language", "license", "size", "loc", "stars"}
	Refreshed = map[string]bool{"language": true, "size": true, "loc": true, "stars": true}
)

// bytesPerLine estimates lines of code from a forge's bytes of a language.
const bytesPerLine = 35

// Detail is what the package manager says of a package.
type Detail struct{ Description, URL, Size, License string }

// Source is a system's package manager, as update needs it.
type Source interface {
	// Detail returns a package's details, or false.
	Detail(name string) (Detail, bool)
	// RecipeURLs returns the URLs in a package's build recipe.
	RecipeURLs(name string) []string
}

// AURSource is the AUR, on Arch.
type AURSource interface {
	AURDetail(name string) (Detail, bool)
	AURRecipeURLs(name string) []string
}

// Updater fills package files.
type Updater struct {
	System   string
	Source   Source
	Force    bool // refresh the details that have a value too
	Gaps     bool // ask the network only for rows that miss a detail
	Lookups  bool // ask the network at all
	Jobs     int
	Verbose  bool
	DryRun   bool
	Repology *repology.Client // nil without Repology
	RepoFor  func(column string) string
	Info     func(format string, args ...any)
	Log      io.Writer // where changes are noted, with Verbose

	http   *http.Client
	github string // "gh", "rest", or "" without lookups
}

// Change is a field to set in a package file.
type Change struct{ ID, Field, Value string }

// Run fills a directory of package files and returns the changes made.
func (u *Updater) Run(directory string) ([]Change, error) {
	u.http = &http.Client{Timeout: 30 * time.Second}
	if u.Lookups {
		u.github = "rest"
		if _, err := exec.LookPath("gh"); err == nil &&
			exec.Command("gh", "auth", "status").Run() == nil {
			u.github = "gh"
		} else if u.Verbose {
			u.Info("gh is missing or not logged in: GitHub allows 60 requests an hour.")
		}
	}
	if u.Verbose {
		u.Info("Updating '%s' from %s...", directory, u.System)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("Cannot read the package files in '%s'.", directory)
	}
	var files []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			files = append(files, filepath.Join(directory, e.Name()))
		}
	}
	sort.Strings(files)
	table, err := catalog.Table(files)
	if err != nil {
		return nil, fmt.Errorf("Cannot read the package files in '%s'.", directory)
	}
	fetched := u.fetchAll(table)
	changes := u.merge(table, fetched)
	if u.Lookups && u.Repology != nil {
		changes = append(changes, u.link(table)...)
	}
	if u.DryRun {
		return changes, nil
	}
	for _, c := range changes {
		if err := SetField(filepath.Join(directory, c.ID), c.Field, c.Value); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

// fetchAll fetches every row's details, Jobs at a time.
func (u *Updater) fetchAll(t output.Table) [][]string {
	fetched := make([][]string, len(t.Rows))
	jobs := u.Jobs
	if jobs < 1 {
		jobs = 1
	}
	work := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < jobs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range work {
				fetched[r] = u.fetch(t, t.Rows[r])
			}
		}()
	}
	for r := range t.Rows {
		work <- r
	}
	close(work)
	wg.Wait()
	return fetched
}

// firstWord returns the first of a cell's names.
func firstWord(cell string) string {
	if f := strings.Fields(cell); len(f) > 0 {
		return f[0]
	}
	return ""
}

// fetch returns a row's new details, in the order of Details.
func (u *Updater) fetch(t output.Table, row []string) []string {
	id := row[0]
	name := t.Get(row, "name")
	if name == "" {
		name = id
	}
	pkg := firstWord(t.Get(row, u.System))
	aurPkg := firstWord(t.Get(row, "aur"))
	currentURL, currentRepo := t.Get(row, "url"), t.Get(row, "repo")
	complete := t.Get(row, "description") != "" && currentURL != "" && t.Get(row, "stars") != "" &&
		t.Get(row, "language") != "" && t.Get(row, "loc") != ""

	var d Detail
	var found bool
	aur, onAUR := u.Source.(AURSource)
	switch {
	case pkg != "":
		d, found = u.Source.Detail(pkg)
	case u.System == "arch" && aurPkg != "" && u.Lookups && onAUR:
		d, found = aur.AURDetail(aurPkg)
	}
	_ = found
	// Ask the network only when lookups are on, and in gaps mode only for
	// rows that miss a detail.
	online := u.Lookups && !(u.Gaps && complete)
	newURL, newRepo := d.URL, ""
	var language, loc, stars string

	// The repository: the current one, else from the fetched or current
	// url, else from the build recipe.
	if currentRepo != "" {
		newRepo = RepoFromURL(currentRepo)
		if newRepo == "" {
			newRepo = currentRepo
		}
	} else {
		newRepo = RepoFromURL(newURL)
		if newRepo == "" && currentURL != "" {
			newRepo = RepoFromURL(currentURL)
		}
		if newRepo == "" && online {
			var urls []string
			recipePkg := pkg
			switch {
			case pkg != "":
				urls = u.Source.RecipeURLs(pkg)
			case u.System == "arch" && aurPkg != "" && onAUR:
				urls = aur.AURRecipeURLs(aurPkg)
				recipePkg = aurPkg
			}
			newRepo = recipeRepo(urls, recipePkg, name)
		}
	}

	// From the repository: the description and license as fallbacks, the
	// homepage when the package manager has no url or only the repository
	// page, the language, the lines, and the stars.
	if newRepo != "" && online {
		f := u.forgeInfo(newRepo)
		if d.Description == "" {
			d.Description = f.description
		}
		if newURL == "" || RepoFromURL(newURL) == newRepo {
			if isHomepage(f.homepage) {
				newURL = f.homepage
			}
			if newURL == "" {
				newURL = newRepo
			}
		}
		language = f.language
		if d.License == "" {
			d.License = f.license
		}
		loc = u.forgeLoc(newRepo)
		stars = f.stars
	}
	if u.Verbose {
		u.Info("Fetched: %s", id)
	}
	values := []string{d.Description, newURL, newRepo, language, d.License, MiB(d.Size), loc, stars}
	for i, v := range values {
		values[i] = Clean(v)
	}
	return values
}

// merge returns the changes: a new value for an empty field, and for a
// refreshed one, or for any with Force; a url that only repeats the
// repository counts as empty.
func (u *Updater) merge(t output.Table, fetched [][]string) []Change {
	var changes []Change
	for r, row := range t.Rows {
		values := fetched[r]
		for i, field := range Details {
			current, value := t.Get(row, field), values[i]
			if value == "" || value == current {
				continue
			}
			repeated := field == "url" && (current == t.Get(row, "repo") || current == values[2])
			if current != "" && !repeated && !Refreshed[field] && !u.Force {
				continue
			}
			u.note(row[0], field, current, value)
			changes = append(changes, Change{row[0], field, value})
		}
	}
	return changes
}

func (u *Updater) note(id, field, old, value string) {
	if u.Verbose && u.Log != nil {
		fmt.Fprintf(u.Log, "%s: %s: \"%s\" -> \"%s\"\n", id, field, old, value)
	}
}

// link fills the repology project and the system names a package lacks,
// from Repology: in gaps mode, only this system's column, and the AUR's on
// Arch, when empty.
func (u *Updater) link(t output.Table) []Change {
	var changes []Change
	columns := []string{"arch", "aur", "void", "debian", "fedora", "openbsd"}
	for _, row := range t.Rows {
		id := row[0]
		cell := func(c string) string { return t.Get(row, c) }
		fields := columns
		if u.Gaps {
			fields = []string{u.System}
			if u.System == "arch" {
				fields = []string{"arch", "aur"}
			}
			if cell(u.System) != "" || (u.System == "arch" && cell("aur") != "") {
				continue
			}
		}
		project := cell("repology")
		if project == "" {
			for _, c := range []string{"arch", "void", "openbsd", "aur", "debian", "fedora"} {
				name := firstWord(cell(c))
				if name == "" {
					continue
				}
				if project = u.Repology.Redirect(u.RepoFor(c), name); project != "" {
					break
				}
			}
			if project == "" {
				continue
			}
			u.note(id, "repology", "", project)
			changes = append(changes, Change{id, "repology", project})
		}
		packages := u.Repology.Project(project)
		if len(packages) == 0 {
			continue
		}
		archName := cell("arch")
		if archName == "" {
			archName = repology.Pick(packages, "arch", project, "")
		}
		for _, field := range fields {
			if cell(field) != "" {
				continue
			}
			// An AUR name is no use where Arch has the package.
			if field == "aur" && archName != "" {
				continue
			}
			if name := repology.Pick(packages, u.RepoFor(field), project, archName); name != "" {
				u.note(id, field, "", name)
				changes = append(changes, Change{id, field, name})
			}
		}
	}
	return changes
}

// Clean puts a value on one line, without tabs or surrounding spaces, and
// with single spaces.
func Clean(value string) string {
	value = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(value)
	value = strings.TrimSpace(value)
	return regexp.MustCompile(`  +`).ReplaceAllString(value, " ")
}

// MiB returns a size, such as "4284.55 KiB", "5388KB", or "12 MB", in MiB,
// or "" for none.
func MiB(size string) string {
	size = strings.TrimSpace(size)
	if size == "" {
		return ""
	}
	end := 0
	for end < len(size) && (size[end] >= '0' && size[end] <= '9' || size[end] == '.') {
		end++
	}
	var number float64
	fmt.Sscanf(size[:end], "%g", &number)
	unit := strings.ToUpper(strings.TrimSpace(size[end:]))
	switch {
	case strings.HasPrefix(unit, "K"):
		number /= 1024
	case strings.HasPrefix(unit, "G"):
		number *= 1024
	case strings.HasPrefix(unit, "M"):
	default:
		number /= 1048576
	}
	if number == 0 {
		return ""
	}
	return fmt.Sprintf("%.2f MiB", number)
}

var (
	forgeRepo = regexp.MustCompile(`^https?://(www\.)?(github\.com|codeberg\.org)/([^/]+)/([^/]+)`)
	srhtRepo  = regexp.MustCompile(`^https?://(git\.sr\.ht)/(~[^/]+)/([^/]+)`)
	gitlab    = regexp.MustCompile(`^https?://(gitlab\.[^/]+|salsa\.debian\.org|invent\.kde\.org)/([^/]+/[^/].*)`)
	recipeURL = regexp.MustCompile(`(git\+)?https?://[^"' )]+`)
	recipeVar = regexp.MustCompile(`\$\{?(pkgname|pkgbase)\}?|%\{?name\}?`)
)

// RepoFromURL returns the repository a url on GitHub, Codeberg, SourceHut,
// or a GitLab server names, or "".
func RepoFromURL(address string) string {
	address = strings.TrimPrefix(address, "git+")
	if cut := strings.IndexAny(address, "?#"); cut >= 0 {
		address = address[:cut]
	}
	if cut := strings.Index(address, "/-/"); cut >= 0 {
		address = address[:cut]
	}
	address = strings.TrimRight(address, "/")
	repo := ""
	if m := forgeRepo.FindStringSubmatch(address); m != nil {
		repo = "https://" + m[2] + "/" + m[3] + "/" + m[4]
	} else if m := srhtRepo.FindStringSubmatch(address); m != nil {
		repo = "https://" + m[1] + "/" + m[2] + "/" + m[3]
	} else if m := gitlab.FindStringSubmatch(address); m != nil {
		repo = "https://" + m[1] + "/" + m[2]
	}
	return strings.TrimSuffix(repo, ".git")
}

func isHomepage(address string) bool {
	return (strings.HasPrefix(address, "http://") || strings.HasPrefix(address, "https://")) &&
		RepoFromURL(address) == ""
}

// RecipeURLs returns the URLs of a build recipe, its name variables
// replaced with the package's base name.
func RecipeURLs(recipe, base string) []string {
	var urls []string
	for _, u := range recipeURL.FindAllString(recipe, -1) {
		urls = append(urls, recipeVar.ReplaceAllString(u, base))
	}
	return urls
}

// recipeRepo returns the repository a recipe's URLs name like the package,
// or like part of its name: a recipe can list several, such as helper
// scripts.
func recipeRepo(urls []string, pkg, name string) string {
	pkg = strings.ToLower(pkg)
	name = strings.ReplaceAll(strings.ToLower(name), " ", "-")
	partial := ""
	for _, u := range urls {
		repo := RepoFromURL(u)
		if repo == "" || strings.Contains(repo, "$") {
			continue
		}
		repoName := strings.ToLower(repo[strings.LastIndex(repo, "/")+1:])
		if repoName == pkg || repoName == name {
			return repo
		}
		if partial == "" && (strings.Contains(pkg, repoName) || strings.Contains(name, repoName)) {
			partial = repo
		}
	}
	return partial
}

// forge is what a repository's host says of it.
type forge struct{ description, homepage, language, license, stars string }

func (u *Updater) getJSON(address string, into any) bool {
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return false
	}
	request.Header.Set("User-Agent", "upkg (https://github.com/sobh/upkg)")
	response, err := u.http.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK && json.NewDecoder(response.Body).Decode(into) == nil
}

// github asks GitHub's API: with gh when it is logged in, else without a
// token.
func (u *Updater) githubJSON(path string, into any) bool {
	if u.github == "gh" {
		out, err := exec.Command("gh", "api", path).Output()
		return err == nil && json.Unmarshal(out, into) == nil
	}
	return u.getJSON("https://api.github.com/"+path, into)
}

func (u *Updater) forgeInfo(repo string) forge {
	var f forge
	switch {
	case strings.HasPrefix(repo, "https://github.com/"):
		var r struct {
			Description string `json:"description"`
			Homepage    string `json:"homepage"`
			Language    string `json:"language"`
			License     *struct {
				SPDX string `json:"spdx_id"`
			} `json:"license"`
			Stars *int `json:"stargazers_count"`
		}
		if u.githubJSON("repos/"+strings.TrimPrefix(repo, "https://github.com/"), &r) {
			f = forge{description: r.Description, homepage: r.Homepage, language: r.Language}
			if r.License != nil && r.License.SPDX != "NOASSERTION" {
				f.license = r.License.SPDX
			}
			if r.Stars != nil {
				f.stars = fmt.Sprint(*r.Stars)
			}
		}
	case strings.HasPrefix(repo, "https://codeberg.org/"):
		var r struct {
			Description string   `json:"description"`
			Website     string   `json:"website"`
			Language    string   `json:"language"`
			Licenses    []string `json:"licenses"`
			Stars       *int     `json:"stars_count"`
		}
		if u.getJSON("https://codeberg.org/api/v1/repos/"+strings.TrimPrefix(repo, "https://codeberg.org/"), &r) {
			f = forge{description: r.Description, homepage: r.Website, language: r.Language,
				license: strings.Join(r.Licenses, " ")}
			if r.Stars != nil {
				f.stars = fmt.Sprint(*r.Stars)
			}
		}
	case strings.HasPrefix(repo, "https://git.sr.ht/"):
	case strings.HasPrefix(repo, "https://"):
		project := gitlabProject(repo)
		var r struct {
			Description string `json:"description"`
			Stars       *int   `json:"star_count"`
		}
		if u.getJSON(project, &r) {
			f.description = r.Description
			if r.Stars != nil {
				f.stars = fmt.Sprint(*r.Stars)
			}
		}
		var languages map[string]float64
		if u.getJSON(project+"/languages", &languages) {
			f.language = largest(languages)
		}
	}
	return f
}

// gitlabProject returns a GitLab repository's API address.
func gitlabProject(repo string) string {
	host, path, _ := strings.Cut(strings.TrimPrefix(repo, "https://"), "/")
	return "https://" + host + "/api/v4/projects/" + strings.ReplaceAll(path, "/", "%2F")
}

// forgeLoc returns the lines of a repository's largest language: its bytes
// on GitHub or Codeberg over bytesPerLine.
func (u *Updater) forgeLoc(repo string) string {
	var languages map[string]float64
	switch {
	case strings.HasPrefix(repo, "https://github.com/"):
		if !u.githubJSON("repos/"+strings.TrimPrefix(repo, "https://github.com/")+"/languages", &languages) {
			return ""
		}
	case strings.HasPrefix(repo, "https://codeberg.org/"):
		if !u.getJSON("https://codeberg.org/api/v1/repos/"+strings.TrimPrefix(repo, "https://codeberg.org/")+"/languages", &languages) {
			return ""
		}
	default:
		return ""
	}
	most := 0.0
	for _, bytes := range languages {
		most = math.Max(most, bytes)
	}
	if lines := int(math.Floor(most / bytesPerLine)); lines > 0 {
		return fmt.Sprint(lines)
	}
	return ""
}

func largest(languages map[string]float64) string {
	best, most := "", -1.0
	for name, bytes := range languages {
		if bytes > most || (bytes == most && name < best) {
			best, most = name, bytes
		}
	}
	return best
}

// Fetch returns a URL's body, or "".
func Fetch(client *http.Client, address string) string {
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return ""
	}
	request.Header.Set("User-Agent", "upkg (https://github.com/sobh/upkg)")
	response, err := client.Do(request)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ""
	}
	body, _ := io.ReadAll(response.Body)
	return string(body)
}

// PathEscape escapes a name for a URL path.
func PathEscape(name string) string { return url.PathEscape(name) }

// SetField sets a field in a package file: in place of its line, else
// before the first field that follows it in catalog.Fields, else at the
// end. The other lines, comments included, stay; the file keeps its mode.
func SetField(file, field, value string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	rank := map[string]int{}
	for i, name := range catalog.Fields {
		rank[name] = i + 1
	}
	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	found, before := -1, -1
	for i, line := range lines {
		if strings.HasPrefix(line, field+":") {
			found = i
		}
		key, _, ok := strings.Cut(line, ":")
		if ok && found < 0 && before < 0 && regexp.MustCompile(`^[a-z]+$`).MatchString(key) &&
			rank[key] > rank[field] {
			before = i
		}
	}
	entry := field + ": " + value
	var out []string
	for i, line := range lines {
		if i == found {
			out = append(out, entry)
			continue
		}
		if found < 0 && i == before {
			out = append(out, entry)
		}
		out = append(out, line)
	}
	if found < 0 && before < 0 {
		out = append(out, entry)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(strings.Join(out, "\n") + "\n")
	return err
}
