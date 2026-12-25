package pkgmgr

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	versionEnd    = regexp.MustCompile(`-[0-9][^-]*$`)
	versionFlavor = regexp.MustCompile(`-[0-9][^-]*-[^-]*$`)
	lastDash      = regexp.MustCompile(`-[^-]*$`)
)

// splitPkgver splits "name-version" before the version: at the last "-"
// before a digit, then at the one before a version and a flavor, as
// OpenBSD's vim-9.1-gtk3, else at the last "-"; so qt6-3d-6.11.2_1 is
// qt6-3d and 6.11.2_1.
func splitPkgver(pkgver string) (name, version string) {
	at := versionEnd.FindStringIndex(pkgver)
	if at == nil {
		at = versionFlavor.FindStringIndex(pkgver)
	}
	if at == nil {
		at = lastDash.FindStringIndex(pkgver)
	}
	if at == nil {
		return pkgver, ""
	}
	return pkgver[:at[0]], pkgver[at[0]+1:]
}

// filesOf returns a package's files from its file list: the lines that
// are paths, without a symlink's target, and not "/.".
func filesOf(pkg string, out string) Records {
	var records Records
	for _, line := range lines(out) {
		if !strings.HasPrefix(line, "/") {
			continue
		}
		if cut := strings.Index(line, " -> "); cut >= 0 {
			line = line[:cut]
		}
		if line != "/." {
			records = append(records, []string{pkg, line})
		}
	}
	return records
}

// eachFiles runs a file list command for each package, as files does on
// the systems whose command takes one package.
func eachFiles(names []string, command ...string) (Records, error) {
	var records Records
	var failed error
	for _, pkg := range names {
		out, err := query(append(append([]string{}, command...), pkg)...)
		if err != nil {
			failed = err
		}
		records = append(records, filesOf(pkg, out)...)
	}
	return records, failed
}

// notInstalled reports a package that is not installed, as Void's and
// OpenBSD's queries need.
func notInstalled(pkg string) {
	fmt.Fprintf(os.Stderr, "upkg: error: %s is not installed.\n", pkg)
}

// DependentsBackend is a backend whose package manager will not remove a
// package that others depend on: it names those others.
type DependentsBackend interface {
	// Dependents returns the installed packages that depend on any of
	// the names, but are not among them.
	Dependents(names []string) []string
}

// Cascade returns the installed packages that depend on any of the names,
// and those that depend on them in turn, sorted.
func Cascade(b DependentsBackend, names []string) []string {
	seen := setOf(names)
	var found []string
	for next := names; len(next) > 0; {
		var more []string
		for _, name := range b.Dependents(next) {
			if !seen[name] {
				seen[name] = true
				more = append(more, name)
			}
		}
		found = append(found, more...)
		next = more
	}
	return uniqueSorted(found)
}

// newOnes returns, when wanted, the names that are not installed yet: those
// to mark as dependencies after installing, where the package manager marks
// in a command of its own.
func newOnes(b Backend, names []string, wanted bool) []string {
	if !wanted {
		return nil
	}
	installed := setOf(b.Installed())
	var fresh []string
	for _, name := range names {
		if !installed[name] {
			fresh = append(fresh, name)
		}
	}
	return fresh
}

// pick returns the records of the names, reporting each that is not
// installed; with no names, every record.
func pick(records Records, names []string) (Records, error) {
	if len(names) == 0 {
		return records, nil
	}
	byName := map[string]Records{}
	for _, record := range records {
		byName[record[0]] = append(byName[record[0]], record)
	}
	var picked Records
	var failed error
	for _, name := range names {
		found, ok := byName[name]
		if !ok {
			notInstalled(name)
			failed = Status(1)
			continue
		}
		picked = append(picked, found...)
		delete(byName, name)
	}
	return picked, failed
}

// explicitly returns "yes" when a package is in a set, else "no".
func explicitly(set map[string]bool, name string) string {
	if set[name] {
		return "yes"
	}
	return "no"
}

// setOf returns a set of names.
func setOf(names []string) map[string]bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return set
}

// fieldsWith returns each line's field at a position.
func fieldsWith(out string, position int) []string {
	var names []string
	for _, line := range lines(out) {
		if f := strings.Fields(line); len(f) > position {
			names = append(names, f[position])
		}
	}
	return names
}
