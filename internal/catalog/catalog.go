// Package catalog reads upkg's catalog: one file per package, named after
// its id, in TOML (id.toml), and the groups, lists of catalog ids.
package catalog

import (
	"github.com/sobh/upkg/internal/cache"

	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/output"
)

// Fields are a package file's fields, in the order catalog show prints
// them and catalog fill adds them.
var Fields = []string{
	"name", "description", "category", "short", "tags", "groups", "ui", "url",
	"repo", "language", "license", "size", "loc", "stars", "rank", "repology",
	"arch", "aur", "void", "debian", "fedora", "openbsd",
}

// Locations are where the catalog and the groups live.
type Locations struct {
	// Override is UPKG_INDEX.
	Override string
	// ExeDir is the directory of the upkg binary: a checkout's packages/
	// sits next to it, an installed one's in ../share/upkg/packages.
	ExeDir string
	// Cache is the cache's directory, whose catalog/ catalog sync keeps.
	Cache string
	// Config is the user's config directory: XDG_CONFIG_HOME, or
	// ~/.config.
	Config string
	// Groups is UPKG_GROUPS.
	Groups string
}

// Shared returns the shared catalog's directory: UPKG_INDEX, else a
// checkout's packages/, else the synced catalog when it has package files,
// not only an older version's, else the one that came with upkg.
func (l Locations) Shared() string {
	if l.Override != "" {
		return l.Override
	}
	if isDir(filepath.Join(l.ExeDir, "packages")) {
		return filepath.Join(l.ExeDir, "packages")
	}
	synced := cache.Packages(l.Cache)
	if len(PackageFiles(synced)) > 0 {
		return synced
	}
	return l.Shipped()
}

// Shipped returns the catalog that came with upkg: UPKG_INDEX, else a
// checkout's packages/, else ../share/upkg/packages from the binary.
func (l Locations) Shipped() string {
	if l.Override != "" {
		return l.Override
	}
	// Installed: PREFIX/share/upkg/packages; built in a checkout:
	// build/upkg with packages/ beside build/.
	for _, dir := range []string{
		filepath.Join(l.ExeDir, "packages"),
		filepath.Join(l.ExeDir, "..", "share", "upkg", "packages"),
		filepath.Join(l.ExeDir, "..", "packages"),
	} {
		if isDir(dir) {
			return dir
		}
	}
	return filepath.Join(l.ExeDir, "..", "share", "upkg", "packages")
}

// Personal returns the user's own package files' directory.
func (l Locations) Personal() string {
	return filepath.Join(l.Config, "upkg", "packages")
}

// GroupsDir returns the groups' directory: UPKG_GROUPS, else the user's.
func (l Locations) GroupsDir() string {
	if l.Groups != "" {
		return l.Groups
	}
	return filepath.Join(l.Config, "upkg", "groups")
}

// Error is a problem with the catalog or the groups; Code is the exit code.
type Error struct {
	Message string
	Code    int
}

func (e *Error) Error() string { return e.Message }

// Files returns the catalog's package files: the user's, then the shared
// ones the user's do not replace, each in id order.
func (l Locations) Files() ([]string, error) {
	shared := l.Shared()
	if !isDir(shared) {
		return nil, &Error{fmt.Sprintf("Cannot read the catalog '%s'.", shared), 2}
	}
	personal := l.Personal()
	own := map[string]bool{}
	var files []string
	for _, file := range PackageFiles(personal) {
		files = append(files, file)
		own[ID(file)] = true
	}
	for _, file := range PackageFiles(shared) {
		if !own[ID(file)] {
			files = append(files, file)
		}
	}
	return files, nil
}

// Load reads the catalog as a table: the id, then Fields.
func (l Locations) Load() (output.Table, error) {
	files, err := l.Files()
	if err != nil {
		return output.Table{}, err
	}
	if len(files) == 0 {
		return output.Table{}, &Error{"The catalog is empty.", 2}
	}
	return Table(files)
}

// Table reads package files as a table: the id, then Fields.
func Table(files []string) (output.Table, error) {
	t := output.Table{Fields: append([]string{"id"}, Fields...)}
	for _, file := range files {
		values, err := Parse(file)
		if err != nil {
			return output.Table{}, err
		}
		row := []string{ID(file)}
		for _, field := range Fields {
			row = append(row, values[field])
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// Bytes returns a size, such as "4284.55 KiB", "5388KB", "12 MB", or a
// count of bytes, in bytes; "" for no size, or one it cannot read.
func Bytes(size string) string {
	size = strings.TrimSpace(size)
	end := 0
	for end < len(size) && (size[end] >= '0' && size[end] <= '9' || size[end] == '.') {
		end++
	}
	number, err := strconv.ParseFloat(size[:end], 64)
	if err != nil {
		return ""
	}
	switch unit := strings.ToUpper(strings.TrimSpace(size[end:])); {
	case strings.HasPrefix(unit, "K"):
		number *= 1 << 10
	case strings.HasPrefix(unit, "M"):
		number *= 1 << 20
	case strings.HasPrefix(unit, "G"):
		number *= 1 << 30
	case unit != "" && unit != "B":
		return ""
	}
	return strconv.FormatInt(int64(math.Round(number)), 10)
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*$`)

// Check returns the problems of package files, as catalog check prints
// them: bad ids, TOML syntax errors, unknown fields, values of the wrong
// kind, and tabs or line breaks.
func Check(files []string) []string {
	var problems []string
	for _, file := range files {
		if !idPattern.MatchString(ID(file)) {
			problems = append(problems, fmt.Sprintf("%s: bad id: lowercase letters, digits, +.- only", file))
		}
		_, found, err := decodeTOML(file)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", file, err))
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%s: %s", file, problem))
		}
	}
	return problems
}

// GroupIDs returns the ids of groups, in their files' order: names in the
// groups' directory, or paths with a slash. Comments, after #, and blank
// lines are left out.
func (l Locations) GroupIDs(groups ...string) ([]string, error) {
	if len(groups) == 0 {
		return nil, &Error{"Expected at least one group.", 1}
	}
	var ids []string
	for _, group := range groups {
		file := group
		if !strings.Contains(group, "/") {
			file = filepath.Join(l.GroupsDir(), group)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, &Error{fmt.Sprintf("Cannot read the group '%s'.", file), 2}
		}
		for _, line := range strings.Split(string(data), "\n") {
			line, _, _ = strings.Cut(line, "#")
			if line = strings.TrimSpace(line); line != "" {
				ids = append(ids, line)
			}
		}
	}
	return ids, nil
}

// GroupNames returns the groups in the groups' directory, in name order.
func (l Locations) GroupNames() []string {
	var names []string
	for _, file := range listFiles(l.GroupsDir()) {
		names = append(names, filepath.Base(file))
	}
	return names
}

// Unknown returns the ids that are not in the catalog.
func Unknown(t output.Table, ids []string) []string {
	known := map[string]bool{}
	for _, row := range t.Rows {
		known[row[0]] = true
	}
	var unknown []string
	for _, id := range ids {
		if !known[id] {
			unknown = append(unknown, id)
		}
	}
	return unknown
}

// Name is how a package resolves in a column of the catalog.
type Name struct {
	Names   []string // this column's names for it, when it is a catalog id
	Unknown string   // the package, when it is not a catalog id
}

// Names resolves packages in a column, such as arch or void: a catalog
// id becomes its names there; an id without one is left out, and listed in
// missing, unless the column is the AUR or, on Arch, the AUR has it; a
// package that is not an id comes back as Unknown, for the system or
// Repology to find.
func Names(t output.Table, column string, packages []string) (names []Name, missing []string) {
	cells := map[string]string{}
	aur := map[string]string{}
	for _, row := range t.Rows {
		cells[row[0]] = t.Get(row, column)
		aur[row[0]] = t.Get(row, "aur")
	}
	for _, p := range packages {
		if p == "" {
			continue
		}
		cell, known := cells[p]
		switch {
		case !known:
			names = append(names, Name{Unknown: p})
		case cell != "":
			names = append(names, Name{Names: strings.Fields(cell)})
		case column != "aur" && !(column == "arch" && aur[p] != ""):
			missing = append(missing, p)
		}
	}
	return names, missing
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// listFiles returns a directory's regular files, in name order.
func listFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files
}
