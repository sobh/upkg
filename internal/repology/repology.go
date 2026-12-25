// Package repology asks Repology which packages each system has of a
// project: no more than a request a second, from a client that names
// itself, its answers cached for a week in the format the shell version
// keeps them in.
package repology

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/web"
)

// Site is Repology.
const Site = "https://repology.org"

// cacheDays is how long an answer is kept.
const cacheDays = 7

// Package is a package in a project, with the fields upkg keeps.
type Package struct {
	Repo     string   `json:"repo"`
	Srcname  string   `json:"srcname,omitempty"`
	Binname  string   `json:"binname,omitempty"`
	Binnames []string `json:"binnames,omitempty"`
	Status   string   `json:"status,omitempty"`
}

// names returns the package's binary names, else its source name.
func (p Package) names() []string {
	if len(p.Binnames) > 0 {
		return p.Binnames
	}
	if p.Binname != "" {
		return []string{p.Binname}
	}
	if p.Srcname != "" {
		return []string{p.Srcname}
	}
	return nil
}

// kept matches the repositories upkg can use.
var kept = regexp.MustCompile(`^(arch|aur|openbsd)$|^(void|debian|ubuntu|fedora)_`)

// Client asks Repology.
type Client struct {
	Root     string // the cache's directory
	Override bool   // whether the cache was set with UPKG_CACHE

	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// New returns a client caching in a cache's repology/ directory.
func New(root string, override bool) *Client {
	return &Client{
		Root: root, Override: override,
		http: &http.Client{
			Timeout: 30 * time.Second,
			// project-by answers with a redirect, which is the answer.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) dir() string { return filepath.Join(c.Root, "repology") }

func (c *Client) writable() bool { return cache.Writable(c.Root, c.dir(), c.Override) }

// wait keeps to a request a second: in this run, and across runs through
// the cache's .last file; without a cache to note the time in, it waits a
// second every time.
func (c *Client) wait() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if since := time.Since(c.last); since < time.Second {
		time.Sleep(time.Second - since)
	}
	if !c.writable() {
		time.Sleep(time.Second)
		c.last = time.Now()
		return
	}
	last := filepath.Join(c.dir(), ".last")
	now := time.Now().Unix()
	if data, err := os.ReadFile(last); err == nil &&
		strings.TrimSpace(string(data)) == strconv.FormatInt(now, 10) {
		time.Sleep(time.Second)
		now = time.Now().Unix()
	}
	os.WriteFile(last, []byte(strconv.FormatInt(now, 10)+"\n"), 0o644)
	c.last = time.Now()
}

// request asks Repology, as a polite client.
func (c *Client) request(address string) (*http.Response, error) {
	c.wait()
	return web.Request(c.http, address)
}

// projectName matches the names Repology's projects have.
var projectName = regexp.MustCompile(`^[a-z0-9+._:-]+$`)

// Project returns a project's packages in the repositories upkg can use,
// nil when there are none or Repology cannot say.
func (c *Client) Project(name string) []Package {
	if !projectName.MatchString(name) {
		return nil
	}
	file := filepath.Join(c.dir(), "project-"+name)
	if cache.Fresh(file, cacheDays) {
		return decode(file)
	}
	response, err := c.request(Site + "/api/v1/project/" + name)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil
	}
	var all []Package
	if json.Unmarshal(body, &all) != nil {
		return nil
	}
	var packages []Package
	for _, p := range all {
		if kept.MatchString(p.Repo) {
			packages = append(packages, p)
		}
	}
	trimmed, _ := json.Marshal(packages)
	if packages == nil {
		trimmed = []byte("[]")
	}
	if c.writable() {
		cache.Write(file, append(trimmed, '\n'))
	}
	return packages
}

func decode(file string) []Package {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var packages []Package
	if json.Unmarshal(data, &packages) != nil {
		return nil
	}
	return packages
}

// Redirect returns the project a repository's package of a binary name
// belongs to, or "".
func (c *Client) Redirect(repo, name string) string {
	file := filepath.Join(c.dir(), "target-"+repo+"-"+name)
	// A cached "-" means Repology has no such package.
	if cache.Fresh(file, cacheDays) {
		data, _ := os.ReadFile(file)
		if project := strings.TrimSpace(string(data)); project != "-" {
			return project
		}
		return ""
	}
	query := url.Values{"repo": {repo}, "name_type": {"binname"},
		"target_page": {"api_v1_project"}, "name": {name}}
	response, err := c.request(Site + "/tools/project-by?" + query.Encode())
	if err != nil {
		return ""
	}
	response.Body.Close()
	project, known := redirectAnswer(response.StatusCode, response.Header.Get("Location"))
	if known && c.writable() {
		answer := project
		if answer == "" {
			answer = "-"
		}
		cache.Write(file, []byte(answer+"\n"))
	}
	return project
}

// redirectAnswer reads a project-by answer: a redirect names the project,
// a 404 says there is none. Anything else, such as a 503, is not known, and
// not cached, so that a later call asks again.
func redirectAnswer(status int, location string) (project string, known bool) {
	switch {
	case status == http.StatusNotFound:
		return "", true
	case status >= 300 && status < 400 && location != "":
		// Project names such as fonts:noto-emoji come URL-encoded.
		project, _ = url.PathUnescape(location[strings.LastIndex(location, "/")+1:])
		return project, project != ""
	}
	return "", false
}

// Pick returns the name a repository's packages of a project have, for a
// package that is the Arch package archName: that name, when the
// repository has it; nothing for a part of a split project; else the
// project's name; else the name that shares the most words with the
// project and the Arch name, leaving out libraries, bindings, and
// development, documentation, and debug packages, unless the Arch name is
// one, and preferring builds from source.
func Pick(packages []Package, repo, project, archName string) string {
	var archAll []string
	var list []string
	for _, p := range packages {
		if p.Repo == "arch" {
			archAll = append(archAll, p.names()...)
		}
		if p.Repo != repo {
			continue
		}
		for _, name := range p.names() {
			if repo == "aur" && vcs.MatchString(name) {
				continue
			}
			list = append(list, name)
		}
	}
	for _, name := range list {
		if archName != "" && name == archName {
			return archName
		}
	}
	if archName != "" && archName != project {
		for _, name := range archAll {
			if name == project {
				return ""
			}
		}
	}
	for _, name := range list {
		if name == project {
			return project
		}
	}
	words := regexp.MustCompile(`[^a-z0-9]+`).Split(strings.ToLower(project+" "+archName), -1)
	best, bestScore := "", 0.0
	for _, name := range list {
		if weak(name, archName) {
			continue
		}
		score := 0.0
		for _, word := range words {
			if len(word) > 1 && strings.Contains(strings.ToLower(name), word) {
				score++
			}
		}
		if strings.HasSuffix(name, "-bin") {
			score -= 0.5
		}
		if best == "" || score > bestScore || (score == bestScore && len(name) < len(best)) {
			best, bestScore = name, score
		}
	}
	return best
}

// Choose is Pick, with how sure it is: sure when the repository has none
// of the project (name is ""), or the name is the Arch name or the
// project's, or it is the only candidate; else candidates are the names
// Pick chose among, for the user to settle.
func Choose(packages []Package, repo, project, archName string) (name string, candidates []string, sure bool) {
	seen := map[string]bool{}
	for _, p := range packages {
		if p.Repo != repo {
			continue
		}
		for _, n := range p.names() {
			if repo == "aur" && vcs.MatchString(n) || seen[n] || weak(n, archName) {
				continue
			}
			seen[n] = true
			candidates = append(candidates, n)
		}
	}
	name = Pick(packages, repo, project, archName)
	sure = name == "" || name == archName || name == project || len(candidates) <= 1
	return name, candidates, sure
}

var (
	vcs        = regexp.MustCompile(`-(git|svn|hg|bzr|cvs)$`)
	gir        = regexp.MustCompile(`^gir[0-9]`)
	library    = regexp.MustCompile(`^lib`)
	tool       = regexp.MustCompile(`-(bin|tools|utils|progs)$`)
	subpackage = regexp.MustCompile(`-(dev|devel|doc|docs|dbg|debuginfo|debugsource|static)$`)
)

// weak reports a name that is rarely the package meant: a binding, a
// library, or a part such as -dev or -doc, unless the Arch name is such a
// part too, as zsh-doc.
func weak(name, archName string) bool {
	if gir.MatchString(name) || strings.Contains(name, "+") {
		return true
	}
	if library.MatchString(name) && !tool.MatchString(name) {
		return true
	}
	if suffix := subpackage.FindString(name); suffix != "" {
		return !strings.HasSuffix(archName, suffix)
	}
	return false
}

// Repo returns Repology's repository of a column: arch, aur, and openbsd
// as they are; void_ARCH; on Debian and Fedora themselves, debian_N,
// fedora_N, or ubuntu_N_N from /etc/os-release; else their rolling
// repositories, debian_unstable and fedora_rawhide, which Newest turns
// into the newest release a project is in.
func Repo(column, system, override string) string {
	if column == system && override != "" {
		return override
	}
	switch column {
	case "void":
		machine := "x86_64"
		if system == "void" {
			if out, err := exec.Command("uname", "-m").Output(); err == nil {
				machine = strings.TrimSpace(string(out))
			}
		}
		return "void_" + machine
	case "debian", "fedora":
		if column == system {
			if release := osRelease(); release != "" {
				return release
			}
		}
		return rolling[column]
	}
	return column
}

// rolling are Debian's and Fedora's rolling repositories.
var rolling = map[string]string{"debian": "debian_unstable", "fedora": "fedora_rawhide"}

// release matches a numbered release's repository, such as debian_14.
var release = regexp.MustCompile(`^(debian|fedora)_([0-9]+)$`)

// Newest returns, for a rolling repository, the newest numbered release of
// its system that packages are in, such as debian_14 for debian_unstable:
// Repology has every release, and each lags the rolling one less than
// the stable one does; else, and for any other repository, repo.
func Newest(packages []Package, repo string) string {
	best, newest := repo, -1
	for _, p := range packages {
		m := release.FindStringSubmatch(p.Repo)
		if m == nil || rolling[m[1]] != repo {
			continue
		}
		if n, _ := strconv.Atoi(m[2]); n > newest {
			best, newest = p.Repo, n
		}
	}
	return best
}

// osRelease returns this system's Repology repository from
// /etc/os-release, or "".
func osRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, found := strings.Cut(line, "="); found {
			fields[key] = strings.Trim(value, `"'`)
		}
	}
	switch fields["ID"] {
	case "debian", "fedora":
		if fields["VERSION_ID"] != "" {
			return fields["ID"] + "_" + fields["VERSION_ID"]
		}
	case "ubuntu":
		return "ubuntu_" + strings.ReplaceAll(fields["VERSION_ID"], ".", "_")
	}
	return ""
}
