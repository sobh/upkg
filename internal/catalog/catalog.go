// Package catalog reads upkg's catalog: one file per package, named after
// its id, with one "field: value" line per detail, and the groups, lists of
// catalog ids.
package catalog

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sobh/upkg/internal/output"
)

// Fields are a package file's fields, in the order catalog show prints
// them and catalog update adds them.
var Fields = []string{
	"name", "description", "category", "short", "tags", "groups", "ui", "url",
	"repo", "language", "license", "size", "loc", "stars", "rank", "repology",
	"arch", "aur", "void", "debian", "fedora", "openbsd",
}

// Locations are where the catalog and the groups live.
type Locations struct {
	// Override is UPKG_CATALOG.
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

// Shared returns the shared catalog's directory: UPKG_CATALOG, else a
// checkout's packages/, else the synced catalog, else the one that came
// with upkg.
func (l Locations) Shared() string {
	if l.Override != "" {
		return l.Override
	}
	if isDir(filepath.Join(l.ExeDir, "packages")) {
		return filepath.Join(l.ExeDir, "packages")
	}
	synced := filepath.Join(l.Cache, "catalog")
	if entries, err := os.ReadDir(synced); err == nil && len(entries) > 0 {
		return synced
	}
	return l.Shipped()
}

// Shipped returns the catalog that came with upkg: UPKG_CATALOG, else a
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
// ones the user's do not replace, each in name order.
func (l Locations) Files() ([]string, error) {
	shared := l.Shared()
	if !isDir(shared) {
		return nil, &Error{fmt.Sprintf("Cannot read the catalog '%s'.", shared), 2}
	}
	personal := l.Personal()
	own := map[string]bool{}
	var files []string
	for _, file := range listFiles(personal) {
		files = append(files, file)
		own[filepath.Base(file)] = true
	}
	for _, file := range listFiles(shared) {
		if !own[filepath.Base(file)] {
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
		row := []string{filepath.Base(file)}
		for _, field := range Fields {
			row = append(row, values[field])
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// Parse reads a package file's fields: "field: value" lines, the value's
// tabs as spaces; lines starting with "+" continue the last field, after a
// space; lines starting with # and blank lines are skipped.
func Parse(file string) (map[string]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	values := map[string]string{}
	last := ""
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "+") {
			if last != "" {
				text := strings.TrimPrefix(strings.TrimPrefix(line, "+"), " ")
				values[last] += " " + strings.ReplaceAll(text, "\t", " ")
			}
			continue
		}
		key, text, _ := strings.Cut(line, ":")
		values[key] = strings.ReplaceAll(strings.TrimLeft(text, " \t"), "\t", " ")
		last = key
	}
	return values, scanner.Err()
}

var (
	idPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*$`)
	fieldPattern = regexp.MustCompile(`^[a-z]+:`)
)

// Check returns the problems of package files, as catalog check prints
// them: bad ids, lines that are not "field: value", unknown or repeated
// fields, and tabs.
func Check(files []string) []string {
	known := map[string]bool{}
	for _, field := range Fields {
		known[field] = true
	}
	var problems []string
	for _, file := range files {
		if !idPattern.MatchString(filepath.Base(file)) {
			problems = append(problems, fmt.Sprintf("%s: bad id: lowercase letters, digits, +.- only", file))
		}
		f, err := os.Open(file)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", file, err))
			continue
		}
		seen := map[string]bool{}
		scanner := bufio.NewScanner(f)
		for number := 1; scanner.Scan(); number++ {
			line := scanner.Text()
			if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
				continue
			}
			// Continuations too: a tab in one would split the value.
			if strings.Contains(line, "\t") {
				problems = append(problems, fmt.Sprintf("%s:%d: a tab in the value", file, number))
			}
			if strings.HasPrefix(line, "+") {
				continue
			}
			if !fieldPattern.MatchString(line) {
				problems = append(problems, fmt.Sprintf("%s:%d: not \"field: value\": %s", file, number, line))
				continue
			}
			key, _, _ := strings.Cut(line, ":")
			if !known[key] {
				problems = append(problems, fmt.Sprintf("%s:%d: unknown field \"%s\"", file, number, key))
			}
			if seen[key] {
				problems = append(problems, fmt.Sprintf("%s:%d: repeated field \"%s\"", file, number, key))
			}
			seen[key] = true
		}
		if err := scanner.Err(); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", file, err))
		}
		f.Close()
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
