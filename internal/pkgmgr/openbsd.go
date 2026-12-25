package pkgmgr

import (
	"os"
	"regexp"
	"strings"

	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/system"
)

// openbsd is OpenBSD: pkg_add, pkg_delete, and pkg_info.
type openbsd struct{ env Env }

// Install installs with pkg_add, -a as dependencies.
func (b *openbsd) Install(r *system.Runner, names []string, o InstallOptions) error {
	args := []string{"pkg_add"}
	if o.Reinstall {
		args = append(args, "-r", "-D", "installed")
	}
	if o.AsDeps {
		args = append(args, "-a")
	}
	return r.RunRoot(append(args, names...)...)
}

// Remove deletes the packages, then the dependencies nothing needs any
// more: with names, pkg_delete -a deletes only those not installed
// manually. With cascade, it deletes the packages that depend on them too,
// which pkg_delete cannot find itself.
func (b *openbsd) Remove(r *system.Runner, names []string, cascade bool) error {
	if cascade {
		names = append(names, Cascade(b, names)...)
	}
	if err := r.RunRoot(append([]string{"pkg_delete"}, names...)...); err != nil {
		return err
	}
	return r.RunRoot("pkg_delete", "-a")
}

// Mark tags installed packages with pkg_add: -aa as installed
// automatically; without, as installed manually, which pkg_add does to an
// installed package it is given.
func (b *openbsd) Mark(r *system.Runner, names []string, asDeps bool) error {
	args := []string{"pkg_add"}
	if asDeps {
		args = append(args, "-aa")
	}
	return r.RunRoot(append(args, names...)...)
}

// Dependents reads pkg_info -qR, the packages that require each, as
// name-version.
func (b *openbsd) Dependents(names []string) []string {
	wanted := setOf(names)
	var found []string
	for _, name := range names {
		out, _ := quiet("pkg_info", "-qR", name)
		for _, pkgver := range lines(out) {
			if dependent := openbsdVersion.ReplaceAllString(strings.TrimSpace(pkgver), ""); !wanted[dependent] {
				found = append(found, dependent)
			}
		}
	}
	return uniqueSorted(found)
}

// openbsdVersion matches a package's version, after its name.
var openbsdVersion = regexp.MustCompile(`-[0-9].*`)

func (b *openbsd) Upgrade(r *system.Runner, o UpgradeOptions) error {
	return r.RunRoot(yesIf(o.Confirmed, "pkg_add", "-u")...)
}

// Search reads pkg_info -Q: "name-version", "(installed)" when installed;
// it has no descriptions.
func (b *openbsd) Search(term string) (Records, error) {
	out, err := query("pkg_info", "-Q", term)
	var records Records
	for _, line := range lines(out) {
		f := strings.Fields(line)
		installed := "no"
		if strings.Contains(line, "(installed)") {
			installed = "yes"
		}
		name, version := splitPkgver(f[0])
		records = append(records, []string{name, version, "", installed, ""})
	}
	return records, err
}

var openbsdPkgver = regexp.MustCompile(`^.*[:/]`)

// Info reads pkg_info: "Information for inst:name-version", the Comment's
// next line, and WWW.
func (b *openbsd) Info(names []string) (Records, error) {
	var records Records
	var failed error
	for _, pkg := range names {
		out, err := query("pkg_info", pkg)
		if err != nil {
			failed = err
		}
		if out == "" {
			continue
		}
		var pkgver, comment, url string
		text := strings.Split(out, "\n")
		for i, line := range text {
			switch {
			case strings.HasPrefix(line, "Information for "):
				f := strings.Fields(line)
				if len(f) >= 3 {
					pkgver = strings.TrimSuffix(openbsdPkgver.ReplaceAllString(f[2], ""), ".tgz")
				}
			case line == "Comment:" && i+1 < len(text):
				comment = text[i+1]
			case strings.HasPrefix(line, "WWW: "):
				url = strings.Fields(line)[1]
			}
		}
		name, version := splitPkgver(pkgver)
		records = append(records, []string{name, version, "", "", "", url, "", comment})
	}
	return records, failed
}

// Inventory reads pkg_info, "name-version comment" a line, and pkg_info
// -mq for the packages installed by name; pkg_info has no size for them
// all, and the repository is left empty, as search leaves it.
func (b *openbsd) Inventory(names []string) (Records, error) {
	out, err := query("pkg_info")
	manual, _ := quiet("pkg_info", "-mq")
	explicit := setOf(lines(manual))
	var records Records
	for _, line := range lines(out) {
		pkgver, comment, _ := strings.Cut(line, " ")
		name, version := splitPkgver(pkgver)
		records = append(records, []string{name, version, "", "", explicitly(explicit, pkgver),
			strings.TrimSpace(comment)})
	}
	picked, pickErr := pick(records, names)
	if err == nil {
		err = pickErr
	}
	return picked, err
}

func (b *openbsd) Files(names []string) (Records, error) {
	return eachFiles(names, "pkg_info", "-L")
}

// Owner reads pkg_info -E: "path: name-version".
func (b *openbsd) Owner(path string) (Records, error) {
	out, err := query("pkg_info", "-E", path)
	var records Records
	for _, line := range lines(out) {
		file, pkgver, found := strings.Cut(line, ": ")
		if !found || !strings.HasPrefix(file, "/") {
			continue
		}
		name, version := splitPkgver(strings.Fields(pkgver)[0])
		records = append(records, []string{file, name, version})
	}
	return records, err
}

func (b *openbsd) Installed() []string {
	out, _ := quiet("pkg_info", "-q")
	var names []string
	for _, pkgver := range lines(out) {
		names = append(names, regexp.MustCompile(`-[0-9].*`).ReplaceAllString(pkgver, ""))
	}
	return uniqueSorted(names)
}

func (b *openbsd) Available() []string { return b.AvailableWith("") }

// AvailableWith returns the installable names that start with a prefix:
// from the index, else from the mirror.
func (b *openbsd) AvailableWith(prefix string) []string {
	if names, ok := indexAvailable(b.env.Cache, prefix); ok {
		return names
	}
	return withPrefix(b.mirrorNames(), prefix)
}

// IndexRows returns the mirror's packages, by name alone; nothing on this
// system tells when the mirror changes.
func (b *openbsd) IndexRows() ([][]string, []string, error) {
	var rows [][]string
	for _, name := range uniqueSorted(b.mirrorNames()) {
		row := make([]string, index.Fields)
		row[index.Name] = name
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, nil, Status(1)
	}
	return rows, nil, nil
}

// mirrorNames reads the mirror's index.txt, which lists the package files,
// such as bash-5.2.37.tgz.
func (b *openbsd) mirrorNames() []string {
	data, err := os.ReadFile("/etc/installurl")
	if err != nil {
		return nil
	}
	mirror := strings.Fields(string(data))
	if len(mirror) == 0 {
		return nil
	}
	release, _ := quiet("uname", "-r")
	machine, _ := quiet("machine", "-a")
	index := strings.TrimSpace(mirror[0]) + "/" + strings.TrimSpace(release) +
		"/packages/" + strings.TrimSpace(machine) + "/index.txt"
	out, _ := quiet("ftp", "-V", "-o", "-", index)
	var names []string
	version := regexp.MustCompile(`-[0-9].*`)
	for _, file := range fieldsWith(out, 0) {
		f := strings.Fields(file)
		if last := f[len(f)-1]; strings.HasSuffix(last, ".tgz") {
			names = append(names, version.ReplaceAllString(last, ""))
		}
	}
	return names
}

// Upgradable is unknown on OpenBSD without running pkg_add -u.
func (b *openbsd) Upgradable() []string { return nil }

func (b *openbsd) Has(name string) bool {
	out, _ := quiet("pkg_info", "-Q", name)
	for _, line := range lines(out) {
		if strings.HasPrefix(line, name+"-") && len(line) > len(name)+1 &&
			line[len(name)+1] >= '0' && line[len(name)+1] <= '9' {
			return true
		}
	}
	return false
}

// Clean removes the packages kept in PKG_CACHE, when it is a directory.
func (b *openbsd) Clean(r *system.Runner, p CleanOptions) error {
	cache := os.Getenv("PKG_CACHE")
	if info, err := os.Stat(cache); cache == "" || err != nil || !info.IsDir() {
		b.env.Info("No package cache: PKG_CACHE is not set to a directory.")
		return nil
	}
	return r.RunRoot("find", cache, "-type", "f", "-name", "*.tgz", "-exec", "rm", "-f", "{}", "+")
}

func (b *openbsd) Autoremove(r *system.Runner) error { return r.RunRoot("pkg_delete", "-a") }
