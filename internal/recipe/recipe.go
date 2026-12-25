// Package recipe finds a package's source repository in the recipe its
// system builds it from, where its homepage is not one: Arch's and the
// AUR's PKGBUILD, whose source array names the code it downloads. Answers
// are cached for a week.
package recipe

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/popularity"
	"github.com/sobh/upkg/internal/web"
)

const cacheDays = 7

// Client reads recipes.
type Client struct {
	Root     string // the cache's directory
	Override bool   // whether the cache was set with UPKG_CACHE
	// Fetch is how a recipe is downloaded: nil and false when it cannot be.
	Fetch func(address string) ([]byte, bool)
}

// New returns a client caching in a cache's recipes/ directory.
func New(root string, override bool) *Client {
	client := &http.Client{Timeout: 15 * time.Second}
	return &Client{Root: root, Override: override, Fetch: func(address string) ([]byte, bool) {
		body, err := web.Read(client, address)
		return body, err == nil
	}}
}

func (c *Client) dir() string { return filepath.Join(c.Root, "recipes") }

// Cached reports whether a package's answer is cached: asking costs
// nothing then.
func (c *Client) Cached(repository, name string) bool {
	return cache.Fresh(filepath.Join(c.dir(), key(repository, name)), cacheDays)
}

// key names a package's answer in the cache: aur-NAME for the AUR's, else
// arch-NAME.
func key(repository, name string) string {
	if repository == "aur" {
		return "aur-" + filepath.Base(name)
	}
	return "arch-" + filepath.Base(name)
}

// Source returns the source repository an Arch package's recipe downloads
// from, by its repository, aur or another: "" when it names none on a forge,
// or cannot be read. Answers, none included, are cached; failures are not.
func (c *Client) Source(repository, name string) string {
	file := filepath.Join(c.dir(), key(repository, name))
	if cache.Fresh(file, cacheDays) {
		data, _ := os.ReadFile(file)
		return strings.TrimSpace(string(data))
	}
	pkgbuild, ok := c.pkgbuild(repository, name)
	if !ok {
		return ""
	}
	source := Parse(string(pkgbuild))
	if cache.Writable(c.Root, c.dir(), c.Override) {
		cache.Write(file, []byte(source+"\n"))
	}
	return source
}

// pkgbuild downloads a package's PKGBUILD: the AUR's, by its name; else
// Arch's, by its name, then, for a package split from another, by its
// base, which archlinux.org knows.
func (c *Client) pkgbuild(repository, name string) ([]byte, bool) {
	if repository == "aur" {
		return c.Fetch("https://aur.archlinux.org/cgit/aur.git/plain/PKGBUILD?h=" + url.QueryEscape(name))
	}
	if body, ok := c.Fetch(archPKGBUILD(name)); ok {
		return body, true
	}
	info, ok := c.Fetch("https://archlinux.org/packages/search/json/?name=" + url.QueryEscape(name))
	if !ok {
		return nil, false
	}
	base := pkgbase.FindSubmatch(info)
	if base == nil || string(base[1]) == name {
		return nil, false
	}
	return c.Fetch(archPKGBUILD(string(base[1])))
}

var pkgbase = regexp.MustCompile(`"pkgbase":\s*"([^"]+)"`)

// archPKGBUILD returns where Arch's packaging keeps a package base's
// PKGBUILD: its project's name spells + as plus, as libsigc++'s,
// libsigcplusplus.
func archPKGBUILD(base string) string {
	project := strings.ReplaceAll(base, "+", "plus")
	return "https://gitlab.archlinux.org/archlinux/packaging/packages/" + url.PathEscape(project) + "/-/raw/main/PKGBUILD"
}

var (
	assignment  = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)=["']?([^"'()\s]*)["']?\s*$`)
	sourceArray = regexp.MustCompile(`(?s)\bsource(?:_[a-z0-9_]+)?=\((.*?)\)`)
	word        = regexp.MustCompile(`"[^"]*"|'[^']*'|[^\s"']+`)
	variable    = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// Parse returns the first source repository on a forge a PKGBUILD's
// source arrays name: each entry without its NAME:: and git+ prefixes, its
// simple variables, such as $pkgname and $url, filled in; "" for none.
func Parse(pkgbuild string) string {
	vars := map[string]string{}
	for _, m := range assignment.FindAllStringSubmatch(pkgbuild, -1) {
		vars[m[1]] = m[2]
	}
	expand := func(text string) string {
		return variable.ReplaceAllStringFunc(text, func(v string) string {
			m := variable.FindStringSubmatch(v)
			if value, ok := vars[m[1]+m[2]]; ok {
				return value
			}
			return v
		})
	}
	for _, array := range sourceArray.FindAllStringSubmatch(pkgbuild, -1) {
		for _, entry := range word.FindAllString(array[1], -1) {
			entry = expand(strings.Trim(entry, `"'`))
			if _, rest, found := strings.Cut(entry, "::"); found {
				entry = rest
			}
			entry = strings.TrimPrefix(entry, "git+")
			if repo := popularity.ForgeRepository(entry); repo != "" {
				return repo
			}
		}
	}
	return ""
}
