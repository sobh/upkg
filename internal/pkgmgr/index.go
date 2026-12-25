package pkgmgr

import (
	"bytes"
	"errors"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/popularity"
)

// pacman takes a quarter of a second to read its sync databases, for any
// question; the index keeps what search, info, the update marks, and
// completion need, with the AUR's packages too. While pacman.conf or a sync
// database is newer, pacman answers.

// pacmanConf is pacman's config, the first file the index lists.
var pacmanConf = "/etc/pacman.conf"

// Indexer is a backend that reads its package lists into the index: every
// installable package's line, without its popularity but for its page on
// its system's site, and the files whose change makes them stale; every
// backend is one.
type Indexer interface {
	IndexRows() (rows [][]string, dbs []string, err error)
}

// IndexRows returns pacman -Si's packages, every repository's, and the
// AUR's from its dump, which catalog sync keeps.
func (b *arch) IndexRows() ([][]string, []string, error) {
	dbs := []string{pacmanConf}
	dbPath, _ := quiet("pacman-conf", "DBPath")
	dbPath = strings.TrimSuffix(strings.TrimRight(dbPath, "\n"), "/")
	repositories, _ := quiet("pacman-conf", "-l")
	for _, repository := range lines(repositories) {
		dbs = append(dbs, dbPath+"/sync/"+repository+".db")
	}
	rows := pacmanRows(b.pacmanInfo())
	if len(rows) == 0 {
		return nil, nil, errors.New("pacman -Si printed no packages")
	}
	if dump, err := os.ReadFile(b.aurDump()); err == nil {
		for _, line := range lines(string(dump)) {
			f := strings.Split(line, "\t")
			if len(f) < 7 {
				continue
			}
			row := make([]string, index.Fields)
			row[index.Name], row[index.Version], row[index.Repository] = f[0], f[3], "aur"
			row[index.URL], row[index.Description] = f[5], f[6]
			rows = append(rows, row)
		}
	}
	return rows, dbs, nil
}

// pacmanInfo returns pacman -Si's output for every package, read once.
func (b *arch) pacmanInfo() string {
	if !b.infoRead {
		b.info, _ = quiet("pacman", "-Si")
		b.infoRead = true
	}
	return b.info
}

var (
	// listSpaces separates the items of pacman's lists.
	listSpaces = regexp.MustCompile(`  +`)
	// providedVersion is a provide's version, such as =1.0-1.
	providedVersion = regexp.MustCompile(`[<>=][^ ]*`)
)

// pacmanRows returns the index's lines of pacman -Si's packages.
// Unwrapped, pacman -Si pads each key to 16 columns, then ": "; only
// optional dependencies, which the index leaves out, go on to more lines.
// Lists are two spaces apart, and None is empty.
func pacmanRows(out string) [][]string {
	var rows [][]string
	list := func(text string) string {
		text = listSpaces.ReplaceAllString(text, " ")
		if text == "None" {
			return ""
		}
		return text
	}
	f := map[string]string{}
	flush := func() {
		if f["Name"] != "" {
			row := make([]string, index.Fields)
			row[index.Name], row[index.Version], row[index.Repository] = f["Name"], f["Version"], f["Repository"]
			row[index.Size] = bytesOf(f["Installed Size"])
			row[index.Licenses], row[index.URL] = list(f["Licenses"]), list(f["URL"])
			row[index.Depends], row[index.Description] = list(f["Depends On"]), f["Description"]
			row[index.Provides] = providedVersion.ReplaceAllString(list(f["Provides"]), "")
			row[index.Groups] = list(f["Groups"])
			row[index.Page] = "https://archlinux.org/packages/" + f["Repository"] + "/" + f["Architecture"] +
				"/" + f["Name"] + "/"
			rows = append(rows, row)
		}
		clear(f)
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			flush()
		} else if len(line) >= 18 && line[16:18] == ": " {
			f[strings.TrimRight(line[:16], " ")] = line[18:]
		}
	}
	flush()
	return rows
}

// blankFields splits a list at its spaces and tabs, as awk does.
func blankFields(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' })
}

// index returns the index, read once.
func (b *arch) index() *index.Index { return index.Open(b.env.Cache) }

// repositoryRows returns the first repository's line of each name, as
// pacman -Si picks, from the index; ok is false unless it is current.
func (b *arch) repositoryRows(names []string) (rows map[string][]string, ok bool) {
	return indexRows(b.env.Cache, names)
}

// indexRows returns the first line of each name the package manager has,
// not the AUR's, from a cache's index; ok is false unless it is current.
func indexRows(root string, names []string) (rows map[string][]string, ok bool) {
	x := index.Open(root)
	if !x.Current() {
		return nil, false
	}
	rows = map[string][]string{}
	for _, name := range names {
		if _, seen := rows[name]; seen {
			continue
		}
		for _, row := range x.Rows(name) {
			if row[index.Version] != "" && row[index.Repository] != "aur" {
				rows[name] = row
				break
			}
		}
	}
	return rows, true
}

// indexInfo returns info's records of the names from a cache's index, in
// the order asked for, once each; ask answers for those it lacks, and for
// all of them unless it is current.
func indexInfo(root string, names []string, ask func([]string) (Records, error)) (Records, error) {
	rows, ok := indexRows(root, names)
	if !ok {
		return ask(names)
	}
	var missing []string
	for _, name := range names {
		if rows[name] == nil {
			missing = append(missing, name)
		}
	}
	var asked Records
	var err error
	if len(missing) > 0 {
		asked, err = ask(missing)
	}
	var records Records
	done := map[string]bool{}
	for _, name := range names {
		if done[name] {
			continue
		}
		done[name] = true
		if row := rows[name]; row != nil {
			record := append([]string(nil), row[:index.Description+1]...)
			record[index.Description] = listSpaces.ReplaceAllString(record[index.Description], " ")
			records = append(records, record)
			continue
		}
		for _, record := range asked {
			if len(record) > 0 && record[0] == name {
				records = append(records, record)
			}
		}
	}
	return records, err
}

// indexHas reports whether the package manager has a package of the name,
// from a cache's index; ok is false unless it is current.
func indexHas(root, name string) (has, ok bool) {
	rows, ok := indexRows(root, []string{name})
	return rows[name] != nil, ok
}

// indexAvailable returns the names in a cache's index that start with a
// prefix, current or not, as names change seldom; ok is false without an
// index.
func indexAvailable(root, prefix string) (names []string, ok bool) {
	x := index.Open(root)
	if x.Empty() {
		return nil, false
	}
	return x.Names(prefix), true
}

// indexHomepages returns the homepages of the names the index has, empty
// for those without, from a cache's index, when it is current; ask answers
// for the others.
func indexHomepages(root string, names []string, ask func([]string) map[string]popularity.Homepage) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	rows, _ := indexRows(root, names)
	for name, row := range rows {
		pages[name] = popularity.Homepage{Home: row[index.URL]}
	}
	if missing := missingFrom(pages, names); len(missing) > 0 {
		for name, page := range ask(missing) {
			pages[name] = page
		}
	}
	return pages
}

// searchIndex returns the index's repository packages that pacman -Ss
// would find: those whose name, description, or one of whose provides or
// groups matches the term, a regular expression, ignoring case; each field
// on its own, as pacman does, so that ^ anchors at a field's start. ok is
// false without a current index, or for a term Go's regular expressions
// do not take, which pacman then judges.
func (b *arch) searchIndex(term string) (records Records, ok bool, err error) {
	x := b.index()
	if !x.Current() {
		return nil, false, nil
	}
	pattern, compileErr := regexp.Compile("(?i)" + term)
	if compileErr != nil {
		return nil, false, nil
	}
	var installed map[string]bool
	x.Each(func(line []byte) {
		if len(index.Field(line, index.Version)) == 0 || string(index.Field(line, index.Repository)) == "aur" {
			return
		}
		f := index.Split(line)
		matched := pattern.MatchString(f[index.Name]) || pattern.MatchString(f[index.Description])
		for _, value := range append(blankFields(f[index.Provides]), blankFields(f[index.Groups])...) {
			if matched {
				break
			}
			matched = pattern.MatchString(value)
		}
		if !matched {
			return
		}
		if installed == nil {
			installed = map[string]bool{}
			for _, name := range b.Installed() {
				installed[name] = true
			}
		}
		yes := "no"
		if installed[f[index.Name]] {
			yes = "yes"
		}
		records = append(records, []string{f[index.Name], f[index.Version], f[index.Repository], yes,
			f[index.Description]})
	})
	// pacman -Ss fails when it finds nothing.
	if len(records) == 0 {
		return nil, true, Status(1)
	}
	return records, true, nil
}

// indexNames returns the index's names that start with a prefix, the
// repositories' and the AUR's; ok is false without an index.
func (b *arch) indexNames(prefix string) (names []string, ok bool) {
	return indexAvailable(b.env.Cache, prefix)
}

// aurLines returns the index's AUR line of each name it has; ok is false
// without an index. The AUR's lines do not go stale with pacman's lists.
func (b *arch) aurLines(names []string) (lines map[string][]string, ok bool) {
	x := b.index()
	if x.Empty() {
		return nil, false
	}
	lines = map[string][]string{}
	for _, name := range names {
		for _, row := range x.Rows(name) {
			if row[index.Repository] == "aur" {
				lines[name] = row
			}
		}
	}
	return lines, true
}

// searchIndexAUR is the AUR's Search from the index: the packages whose
// name or description has the term, ignoring ASCII case, as the API
// matches, most popular first. It reports false without the AUR's lines,
// for the API to answer.
func (b *arch) searchIndexAUR(term string) ([]aurPackage, bool) {
	x := b.index()
	if x.Empty() {
		return nil, false
	}
	if !plainTerm.MatchString(term) {
		return nil, true
	}
	needle := lowerASCII([]byte(term))
	var found []aurPackage
	seen := false
	x.Each(func(line []byte) {
		if string(index.Field(line, index.Repository)) != "aur" {
			return
		}
		seen = true
		if !bytes.Contains(lowerASCII(index.Field(line, index.Name)), needle) &&
			!bytes.Contains(lowerASCII(index.Field(line, index.Description)), needle) {
			return
		}
		found = append(found, aurFromIndex(index.Split(line)))
	})
	if !seen {
		return nil, false
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Popularity != found[j].Popularity {
			return found[i].Popularity > found[j].Popularity
		}
		return found[i].Name < found[j].Name
	})
	return found, true
}

// aurFromIndex returns an AUR line of the index as the API's package.
func aurFromIndex(row []string) aurPackage {
	p := aurPackage{Name: row[index.Name], Version: row[index.Version], URL: row[index.URL],
		Description: row[index.Description]}
	p.NumVotes, _ = strconv.Atoi(row[index.AURVotes])
	p.Popularity, _ = strconv.ParseFloat(row[index.AURPopularity], 64)
	if strings.Contains(row[index.Outdated], "flagged") {
		// The index has no date, only that it is flagged.
		p.OutOfDate = new(int64)
	}
	return p
}
