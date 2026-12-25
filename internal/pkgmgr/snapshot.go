package pkgmgr

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// pacman takes a quarter of a second to read its sync databases, for any
// question; upkg keeps what search, info, and the update marks need in the
// cache, one package a line of pacman.tsv: name, version, repository, size,
// licenses, url, depends, description, provides, the description as pacman
// prints it, and groups. pacman.values has what search matches, a value a
// line, and pacman.rows each value's line in pacman.tsv; pacman.tsv.dbs
// the files, pacman.conf and the sync databases, that make the snapshot
// stale when newer: then pacman answers. The shell upkg writes and reads
// the same files, so each reads the other's.

// pacmanConf is pacman's config, listed first in pacman.tsv.dbs.
var pacmanConf = "/etc/pacman.conf"

// SnapshotDir returns the directory of the snapshot in a cache.
func SnapshotDir(cache string) string { return filepath.Join(cache, "snapshot") }

// readSnapshot returns the lines of the snapshot in a cache, when it is
// there and current, else nil: its four files are there and not empty,
// and every file it lists is there and not newer.
func readSnapshot(cache string) []byte {
	snapshot := filepath.Join(SnapshotDir(cache), "pacman.tsv")
	info, err := os.Stat(snapshot)
	if err != nil || info.Size() == 0 {
		return nil
	}
	for _, file := range []string{snapshot + ".dbs", strings.TrimSuffix(snapshot, ".tsv") + ".values",
		strings.TrimSuffix(snapshot, ".tsv") + ".rows"} {
		if other, err := os.Stat(file); err != nil || other.Size() == 0 {
			return nil
		}
	}
	listed, err := os.ReadFile(snapshot + ".dbs")
	if err != nil {
		return nil
	}
	for _, file := range lines(string(listed)) {
		if _, err := os.Stat(file); err != nil {
			return nil
		}
		// As find -newer, the file itself, not a link's target.
		if db, err := os.Lstat(file); err != nil || db.ModTime().After(info.ModTime()) {
			return nil
		}
	}
	data, err := os.ReadFile(snapshot)
	if err != nil {
		return nil
	}
	return data
}

// WritePacmanSnapshot writes the snapshot into a directory from pacman
// -Si, with the time it started reading, so that a sync database that
// changes meanwhile counts as newer. Each file is written whole, then
// renamed, readable by everyone.
func WritePacmanSnapshot(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The time on the file system's clock, as the databases' will be.
	start := filepath.Join(dir, "pacman.start")
	if err := os.WriteFile(start, nil, 0o644); err != nil {
		return err
	}
	defer os.Remove(start)
	started, err := os.Stat(start)
	if err != nil {
		return err
	}
	dbs := pacmanConf + "\n"
	dbPath, _ := quiet("pacman-conf", "DBPath")
	dbPath = strings.TrimSuffix(strings.TrimRight(dbPath, "\n"), "/")
	repositories, _ := quiet("pacman-conf", "-l")
	for _, repository := range lines(repositories) {
		dbs += dbPath + "/sync/" + repository + ".db\n"
	}
	out, _ := quiet("pacman", "-Si")
	table := snapshotTable(out)
	if len(table) == 0 {
		return errors.New("pacman -Si printed no packages")
	}
	values, rows := snapshotValues(table)
	parts := []struct {
		name string
		data []byte
	}{
		{"pacman.values", values}, {"pacman.rows", rows}, {"pacman.tsv.dbs", []byte(dbs)},
		{"pacman.tsv", table},
	}
	for _, part := range parts {
		file := filepath.Join(dir, part.name)
		if err := os.WriteFile(file+".part", part.data, 0o644); err != nil {
			return err
		}
		if err := os.Chmod(file+".part", 0o644); err != nil {
			return err
		}
		if part.name == "pacman.tsv" {
			if err := os.Chtimes(file+".part", started.ModTime(), started.ModTime()); err != nil {
				return err
			}
		}
		if err := os.Rename(file+".part", file); err != nil {
			return err
		}
	}
	return nil
}

var (
	// listSpaces separates the items of pacman's lists.
	listSpaces = regexp.MustCompile(`  +`)
	// providedVersion is a provide's version, such as =1.0-1.
	providedVersion = regexp.MustCompile(`[<>=][^ ]*`)
)

// snapshotTable returns the lines of pacman.tsv from pacman -Si's output.
// Unwrapped, pacman -Si pads each key to 16 columns, then ": "; only
// optional dependencies, which the snapshot leaves out, go on to more
// lines. Lists are two spaces apart, and None is empty.
func snapshotTable(out string) []byte {
	var table bytes.Buffer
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
			provides := providedVersion.ReplaceAllString(list(f["Provides"]), "")
			table.WriteString(strings.Join([]string{
				f["Name"], f["Version"], f["Repository"], bytesOf(f["Installed Size"]),
				list(f["Licenses"]), list(f["URL"]), list(f["Depends On"]),
				list(f["Description"]), provides, f["Description"], list(f["Groups"]),
			}, "\t"))
			table.WriteByte('\n')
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
	return table.Bytes()
}

// snapshotValues returns pacman.values, what search matches, each value on
// a line of its own: each package's name, description, provides, and
// groups; and pacman.rows, each value's package, by its line.
func snapshotValues(table []byte) (values, rows []byte) {
	var v, r bytes.Buffer
	for n, line := range lines(string(table)) {
		row := strconv.Itoa(n+1) + "\n"
		value := func(text string) {
			v.WriteString(text + "\n")
			r.WriteString(row)
		}
		f := snapshotFields(line)
		value(f[0])
		value(f[9])
		for _, provide := range blankFields(f[8]) {
			value(provide)
		}
		for _, group := range blankFields(f[10]) {
			value(group)
		}
	}
	return v.Bytes(), r.Bytes()
}

// snapshotFields splits a line of pacman.tsv into its 11 fields, the
// missing ones empty.
func snapshotFields(line string) []string {
	f := strings.Split(line, "\t")
	for len(f) < 11 {
		f = append(f, "")
	}
	return f
}

// blankFields splits a list at its spaces and tabs, as awk does.
func blankFields(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' })
}

// snapshot returns the lines of the current snapshot, read once, or nil.
func (b *arch) snapshot() []byte {
	if !b.snapshotRead {
		b.snapshotData = readSnapshot(b.env.Cache)
		b.snapshotRead = true
	}
	return b.snapshotData
}

// snapshotRows returns the snapshot's rows of the names, in its order:
// only their lines are split.
func snapshotRows(data []byte, names []string) [][]string {
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[name] = true
	}
	var rows [][]string
	for len(data) > 0 {
		line := data
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			line, data = data[:end], data[end+1:]
		} else {
			data = nil
		}
		if tab := bytes.IndexByte(line, '\t'); tab >= 0 && wanted[string(line[:tab])] {
			rows = append(rows, snapshotFields(string(line)))
		}
	}
	return rows
}

// firstRows returns the first repository's row of each name, as pacman
// -Si picks, by name.
func firstRows(rows [][]string) map[string][]string {
	first := map[string][]string{}
	for _, row := range rows {
		if _, ok := first[row[0]]; !ok {
			first[row[0]] = row
		}
	}
	return first
}

// searchSnapshot returns the snapshot's packages that pacman -Ss would
// find: those whose name, description, or one of whose provides or groups
// matches the term, a regular expression, ignoring case; each field on its
// own, as pacman does, so that ^ anchors at a field's start. ok is false
// without a current snapshot, or for a term Go's regular expressions do
// not take, which pacman then judges.
func (b *arch) searchSnapshot(term string) (records Records, ok bool, err error) {
	data := b.snapshot()
	if data == nil {
		return nil, false, nil
	}
	pattern, compileErr := regexp.Compile("(?i)" + term)
	if compileErr != nil {
		return nil, false, nil
	}
	var installed map[string]bool
	for _, line := range lines(string(data)) {
		f := snapshotFields(line)
		matched := pattern.MatchString(f[0]) || pattern.MatchString(f[9])
		for _, value := range append(blankFields(f[8]), blankFields(f[10])...) {
			if matched {
				break
			}
			matched = pattern.MatchString(value)
		}
		if !matched {
			continue
		}
		if installed == nil {
			installed = map[string]bool{}
			for _, name := range b.Installed() {
				installed[name] = true
			}
		}
		yes := "no"
		if installed[f[0]] {
			yes = "yes"
		}
		records = append(records, []string{f[0], f[1], f[2], yes, f[9]})
	}
	// pacman -Ss fails when it finds nothing.
	if len(records) == 0 {
		return nil, true, Status(1)
	}
	return records, true, nil
}
