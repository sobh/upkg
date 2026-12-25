package pkgmgr

import (
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/sobh/upkg/internal/index"
)

// The package lists of Void, Debian, and Fedora, and their configs: a
// change to one makes the index's package manager's fields stale.
var (
	xbpsDB      = "/var/db/xbps"
	xbpsConfigs = []string{"/etc/xbps.d", "/usr/share/xbps.d"}
	aptLists    = "/var/lib/apt/lists"
	aptSources  = []string{"/etc/apt/sources.list", "/etc/apt/sources.list.d"}
	dnfCaches   = []string{"/var/cache/libdnf5", "/var/cache/dnf"}
	dnfRepos    = "/etc/yum.repos.d"
)

// existing returns the paths that are there, globs expanded.
func existing(patterns ...string) []string {
	var found []string
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		found = append(found, matches...)
	}
	return found
}

// xbpsProperties are what xbps-query -Rs "" -p prints for every package,
// a property each run, by the index's field.
var xbpsProperties = map[int]string{
	index.Size: "installed_size", index.URL: "homepage", index.Licenses: "license",
	index.Depends: "run_depends", index.Provides: "provides",
}

// xbpsProperty matches a line of xbps-query -p for every package: pkgver,
// value, and repository.
var xbpsProperty = regexp.MustCompile(`^(\S+): (.*) \((\S+)\)$`)

// IndexRows returns xbps-query -Rs's packages, with the properties
// xbps-query -p prints for every package, each asked at once.
func (b *void) IndexRows() ([][]string, []string, error) {
	outs := map[int]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	ask := func(field int, args ...string) {
		defer wg.Done()
		out, _ := quiet(append([]string{"xbps-query", "-Rs", ""}, args...)...)
		mu.Lock()
		outs[field] = out
		mu.Unlock()
	}
	wg.Add(1 + len(xbpsProperties))
	go ask(index.Name)
	for field, property := range xbpsProperties {
		go ask(field, "-p", property)
	}
	wg.Wait()
	rows := parseXbpsIndex(outs)
	if len(rows) == 0 {
		return nil, nil, Status(1)
	}
	dbs := existing(filepath.Join(xbpsDB, "*", "*-repodata"))
	if len(dbs) > 0 {
		dbs = append(dbs, existing(xbpsConfigs...)...)
	}
	return rows, dbs, nil
}

// parseXbpsIndex returns the index's lines from xbps-query -Rs's output,
// at index.Name, and -p's, at their fields: a value may go on to lines
// that start with a space, and a list has a line per item.
func parseXbpsIndex(outs map[int]string) [][]string {
	var rows [][]string
	byPkgver := map[string][]string{}
	spaces := regexp.MustCompile(`^\[.\] (\S+) +`)
	for _, line := range lines(outs[index.Name]) {
		m := spaces.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		row := make([]string, index.Fields)
		row[index.Name], row[index.Version] = splitPkgver(m[1])
		row[index.Description] = line[len(m[0]):]
		rows = append(rows, row)
		byPkgver[m[1]] = row
	}
	versions := regexp.MustCompile(`[<>=][^ ]*`)
	for field := range xbpsProperties {
		var values []string
		var row []string
		flush := func() {
			if row != nil {
				row[field] = strings.Join(values, " ")
			}
			row, values = nil, nil
		}
		var pending string
		for _, line := range strings.Split(outs[field], "\n") {
			if strings.HasPrefix(line, " ") {
				pending += line
			} else {
				pending = line
			}
			m := xbpsProperty.FindStringSubmatch(pending)
			if m == nil {
				continue
			}
			pending = ""
			next := byPkgver[m[1]]
			if next == nil {
				continue
			}
			if &next[0] != rowStart(row) {
				flush()
				row = next
				row[index.Repository] = m[3]
			}
			value := m[2]
			switch field {
			case index.Size:
				value = bytesOf(value)
			case index.Depends:
				value = versions.ReplaceAllString(value, "")
			case index.Provides:
				value, _ = splitPkgver(value)
			}
			values = append(values, value)
		}
		flush()
	}
	return rows
}

// rowStart returns the address of a row's first field, to tell rows apart.
func rowStart(row []string) *string {
	if len(row) == 0 {
		return nil
	}
	return &row[0]
}

// IndexRows returns apt-cache dumpavail's packages, the candidate version
// of each.
func (b *debian) IndexRows() ([][]string, []string, error) {
	out, _ := quiet("apt-cache", "dumpavail")
	rows := parseDumpavail(out)
	if len(rows) == 0 {
		return nil, nil, Status(1)
	}
	dbs := existing(aptLists)
	if len(dbs) > 0 {
		dbs = append(dbs, existing(aptSources...)...)
	}
	return rows, dbs, nil
}

// parseDumpavail reads apt-cache dumpavail's blocks of "Field: value"
// lines, as Info reads apt-cache show's.
func parseDumpavail(out string) [][]string {
	var rows [][]string
	parens := regexp.MustCompile(` \([^)]*\)`)
	f := map[string]string{}
	flush := func() {
		if f["Package"] != "" {
			row := make([]string, index.Fields)
			row[index.Name], row[index.Version] = f["Package"], f["Version"]
			if kib, err := strconv.ParseInt(f["Installed-Size"], 10, 64); err == nil && kib > 0 {
				row[index.Size] = strconv.FormatInt(kib*1024, 10)
			}
			row[index.URL], row[index.Description] = f["Homepage"], f["Description"]
			row[index.Depends] = strings.ReplaceAll(parens.ReplaceAllString(f["Depends"], ""), ", ", " ")
			row[index.Provides] = strings.ReplaceAll(parens.ReplaceAllString(f["Provides"], ""), ", ", " ")
			row[index.Groups] = f["Section"]
			rows = append(rows, row)
		}
		clear(f)
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			flush()
			continue
		}
		if key, value, found := strings.Cut(line, ": "); found && !strings.HasPrefix(line, " ") {
			if _, seen := f[key]; !seen {
				f[key] = value
			}
		}
	}
	flush()
	return rows
}

// fedoraIndexFormat is the repoquery format of the index's lines: name,
// version, repository, size, license, url, summary, and architecture.
const fedoraIndexFormat = "%{name}\t%{version}-%{release}\t%{repoid}\t%{installsize}\t%{license}\t%{url}\t%{summary}\t%{arch}\n"

// IndexRows returns dnf repoquery's packages, the newest of each.
func (b *fedora) IndexRows() ([][]string, []string, error) {
	out, _ := quiet("dnf", "repoquery", "--quiet", "--latest-limit", "1", "--qf", fedoraIndexFormat)
	rows := parseFedoraIndex(out)
	if len(rows) == 0 {
		return nil, nil, Status(1)
	}
	var dbs []string
	for _, dir := range dnfCaches {
		dbs = append(dbs, existing(filepath.Join(dir, "*", "repodata", "repomd.xml"))...)
	}
	if len(dbs) > 0 {
		dbs = append(dbs, existing(dnfRepos)...)
	}
	return rows, dbs, nil
}

// parseFedoraIndex returns the index's lines from fedoraIndexFormat's, a
// line a name: of a multilib package's, the system's architecture's, not
// i686's.
func parseFedoraIndex(out string) [][]string {
	var rows [][]string
	at, arch := map[string]int{}, map[string]string{}
	for _, f := range tabbed(out) {
		if len(f) < 8 {
			continue
		}
		row := make([]string, index.Fields)
		row[index.Name], row[index.Version], row[index.Repository] = f[0], f[1], f[2]
		if f[3] != "0" {
			row[index.Size] = f[3] // a meta package's is 0
		}
		row[index.Licenses], row[index.URL], row[index.Description] = f[4], f[5], f[6]
		i, seen := at[f[0]]
		switch {
		case !seen:
			at[f[0]] = len(rows)
			rows = append(rows, row)
		case arch[f[0]] == "i686" && f[7] != "i686":
			rows[i] = row
		default:
			continue
		}
		arch[f[0]] = f[7]
	}
	return rows
}

// installedSet returns the installed packages' names.
func installedSet(b Backend) map[string]bool {
	installed := map[string]bool{}
	for _, name := range b.Installed() {
		installed[name] = true
	}
	return installed
}

// searchIndex returns the index's packages that xbps-query -Rs would
// find: the term in the pkgver or description, ignoring case. ok is false
// without a current index.
func (b *void) searchIndex(term string) (records Records, ok bool) {
	x := index.Open(b.env.Cache)
	if !x.Current() {
		return nil, false
	}
	term = strings.ToLower(term)
	var installed map[string]bool
	x.Each(func(line []byte) {
		f := index.Split(line)
		if f[index.Version] == "" || !strings.Contains(strings.ToLower(f[index.Name]+"-"+f[index.Version]), term) &&
			!strings.Contains(strings.ToLower(f[index.Description]), term) {
			return
		}
		if installed == nil {
			installed = installedSet(b)
		}
		records = append(records, []string{f[index.Name], f[index.Version], "", yesNo(installed[f[index.Name]]),
			f[index.Description]})
	})
	return records, true
}

// searchIndex returns the index's packages that dnf repoquery '*term*'
// would find: those whose name matches the glob, ignoring case. ok is false
// without a current index, or for a glob that is not one.
func (b *fedora) searchIndex(term string) (records Records, ok bool) {
	x := index.Open(b.env.Cache)
	glob := strings.ToLower("*" + term + "*")
	if _, err := path.Match(glob, ""); err != nil || !x.Current() {
		return nil, false
	}
	var installed map[string]bool
	x.Each(func(line []byte) {
		if matched, _ := path.Match(glob, strings.ToLower(string(index.Field(line, index.Name)))); !matched {
			return
		}
		f := index.Split(line)
		if f[index.Version] == "" {
			return
		}
		if installed == nil {
			installed = installedSet(b)
		}
		records = append(records, []string{f[index.Name], f[index.Version], f[index.Repository],
			yesNo(installed[f[index.Name]]), f[index.Description]})
	})
	return records, true
}

func yesNo(yes bool) string {
	if yes {
		return "yes"
	}
	return "no"
}
