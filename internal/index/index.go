// Package index keeps the package index in the cache: a line for each
// package this system can install, sorted by name, with what its package
// manager knows of it and its popularity, so that search, info, ls, and
// completion need not ask the package manager, and a name is found by
// halving the file rather than reading it all.
package index

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sobh/upkg/internal/cache"
)

// The fields of a line, tab-separated. The package manager's come first,
// empty where it is not read here, as on systems without a package list:
// then a line has its name and popularity alone. A package in several
// repositories has a line for each, in the package manager's order.
const (
	Name        = iota
	Version     // the newest version
	Repository  // the repository, or aur
	Size        // the installed size, in bytes
	Licenses    // separated by spaces
	URL         // the homepage, as the package manager has it
	Depends     // separated by spaces
	Description // as the package manager prints it
	Provides    // without versions, separated by spaces
	Groups      // separated by spaces

	// The popularity, the same on each line of a package.
	ArchInstalls   // the share of Arch's systems with it
	DebianInstalls // the share of Debian's
	AURVotes
	AURPopularity
	Stars
	Rank
	Outdated // flagged, upstream
	Homepage // the catalog's, else the package manager's, else the AUR's
	Source   // the source repository
	Page     // the package's page on its system's site

	// The package file's, for the packages one names on this system.
	ID       // its id
	Category // such as dev
	Tags     // separated by commas and spaces
	Loc      // the lines of code
	Language // the main language

	Fields // how many there are
)

// File returns the index's file in a cache. Its first line, which starts
// with a tab, lists the files whose change makes the package manager's
// fields stale, its config and package lists, tab-separated; the packages'
// lines follow.
func File(root string) string { return filepath.Join(root, "index.tsv") }

// Begin returns the time to date an index by, the file system's clock as
// it starts reading the package lists, so that a list changed meanwhile
// counts as newer.
func Begin(root string) (time.Time, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return time.Time{}, err
	}
	start := File(root) + ".start"
	if err := os.WriteFile(start, nil, 0o644); err != nil {
		return time.Time{}, err
	}
	defer os.Remove(start)
	info, err := os.Stat(start)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// Write writes the index of rows, each of Fields fields, sorted by name,
// a package's lines in their order, dated begun; dbs are the files whose
// change makes its package manager's fields stale, none where there are
// none. It is written whole, then renamed, readable by everyone.
func Write(root string, rows [][]string, dbs []string, begun time.Time) error {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i][Name] < rows[j][Name] })
	var out bytes.Buffer
	for _, db := range dbs {
		out.WriteString("\t" + db)
	}
	out.WriteByte('\n')
	for _, row := range rows {
		for i := range Fields {
			if i > 0 {
				out.WriteByte('\t')
			}
			if i < len(row) {
				out.WriteString(row[i])
			}
		}
		out.WriteByte('\n')
	}
	file := File(root)
	if err := cache.Write(file+".new", out.Bytes()); err != nil {
		return err
	}
	if err := os.Chtimes(file+".new", begun, begun); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// Index is the index as read, empty when there is none.
type Index struct {
	data    []byte // the packages' lines
	current bool
}

// Read reads the index of a cache; it is current while every file it
// lists is there and not newer, so that its package manager's fields can
// be trusted.
func Read(root string) *Index {
	file := File(root)
	data, err := load(file)
	if err != nil || len(data) == 0 || data[0] != '\t' && data[0] != '\n' {
		return &Index{}
	}
	header, rest, _ := bytes.Cut(data, []byte("\n"))
	x := &Index{data: rest}
	info, err := os.Stat(file)
	dbs := strings.Fields(string(header))
	if err != nil || len(dbs) == 0 {
		return x
	}
	x.current = true
	for _, db := range dbs {
		// As find -newer, the file itself, not a link's target.
		if dbInfo, err := os.Lstat(db); err != nil || dbInfo.ModTime().After(info.ModTime()) {
			x.current = false
			break
		}
	}
	return x
}

var (
	opened   = map[string]*Index{}
	openedMu sync.Mutex
)

// Open returns the index of a cache as Read does, read once for the
// process, so that what reads it shares it.
func Open(root string) *Index {
	openedMu.Lock()
	defer openedMu.Unlock()
	if x, ok := opened[root]; ok {
		return x
	}
	x := Read(root)
	opened[root] = x
	return x
}

// Empty reports whether there is no index.
func (x *Index) Empty() bool { return len(x.data) == 0 }

// Current reports whether its package manager's fields are current.
func (x *Index) Current() bool { return x.current }

// lowerBound returns where the first line whose name is not before key
// starts, by halving: the line around the middle, compared, rules out one
// half.
func (x *Index) lowerBound(key string) int {
	lo, hi := 0, len(x.data)
	for lo < hi {
		mid := lo + (hi-lo)/2
		start := bytes.LastIndexByte(x.data[:mid], '\n') + 1
		if start < lo {
			start = lo
		}
		if string(name(x.data[start:])) < key {
			end := bytes.IndexByte(x.data[start:], '\n')
			if end < 0 {
				return len(x.data)
			}
			lo = start + end + 1
		} else {
			hi = start
		}
	}
	return lo
}

// name returns the name of the line data starts with.
func name(data []byte) []byte {
	if end := bytes.IndexAny(data, "\t\n"); end >= 0 {
		return data[:end]
	}
	return data
}

// Rows returns the lines of a name, split into their fields.
func (x *Index) Rows(key string) [][]string {
	var rows [][]string
	for at := x.lowerBound(key); at < len(x.data); {
		line := x.data[at:]
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		if string(name(line)) != key {
			break
		}
		rows = append(rows, Split(line))
		at += len(line) + 1
	}
	return rows
}

// Names returns the names starting with a prefix, each once, sorted.
func (x *Index) Names(prefix string) []string {
	var names []string
	for at := x.lowerBound(prefix); at < len(x.data); {
		line := x.data[at:]
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		n := string(name(line))
		if !strings.HasPrefix(n, prefix) {
			break
		}
		if len(names) == 0 || names[len(names)-1] != n {
			names = append(names, n)
		}
		at += len(line) + 1
	}
	return names
}

// Each calls f with each line, unsplit, in order.
func (x *Index) Each(f func(line []byte)) {
	data := x.data
	for len(data) > 0 {
		line := data
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			line, data = data[:end], data[end+1:]
		} else {
			data = nil
		}
		f(line)
	}
}

// Split splits a line into its Fields fields, the missing ones empty.
func Split(line []byte) []string {
	f := strings.Split(string(line), "\t")
	for len(f) < Fields {
		f = append(f, "")
	}
	return f
}

// Field returns a line's field i, unsplit, without splitting the others.
func Field(line []byte, i int) []byte {
	for ; i > 0; i-- {
		tab := bytes.IndexByte(line, '\t')
		if tab < 0 {
			return nil
		}
		line = line[tab+1:]
	}
	if tab := bytes.IndexByte(line, '\t'); tab >= 0 {
		return line[:tab]
	}
	return line
}
