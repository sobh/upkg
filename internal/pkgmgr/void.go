package pkgmgr

import (
	"regexp"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// void is Void Linux: xbps.
type void struct{ env Env }

func (b *void) Install(r *system.Runner, names []string, reinstall bool) error {
	flags := "-S"
	if reinstall {
		flags = "-Sf"
	}
	return r.RunRoot(append([]string{"xbps-install", flags}, names...)...)
}

func (b *void) Remove(r *system.Runner, names []string) error {
	return r.RunRoot(append([]string{"xbps-remove", "-R"}, names...)...)
}

func (b *void) Upgrade(r *system.Runner) error { return r.RunRoot("xbps-install", "-Su") }

// Search reads xbps-query -Rs: "[*] name-version  description", [*] when
// installed.
func (b *void) Search(term string) (Records, error) {
	out, err := query("xbps-query", "-Rs", term)
	var records Records
	spaces := regexp.MustCompile(`^[^ ]+ +[^ ]+ +`)
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		installed := "no"
		if f[0] == "[*]" {
			installed = "yes"
		}
		name, version := splitPkgver(f[1])
		records = append(records, []string{name, version, "", installed, spaces.ReplaceAllString(line, "")})
	}
	return records, err
}

// Info reads xbps-query -R's "key: value" lines, values continued on
// tab-indented lines.
func (b *void) Info(names []string) (Records, error) {
	var records Records
	var failed error
	versions := regexp.MustCompile(`[<>=][^ ]*`)
	for _, pkg := range names {
		out, err := query("xbps-query", "-R", pkg)
		if err != nil {
			failed = err
		}
		if out == "" {
			continue
		}
		f := map[string]string{}
		last := ""
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "\t") {
				value := strings.TrimPrefix(line, "\t")
				if f[last] == "" {
					f[last] = value
				} else {
					f[last] += " " + value
				}
				continue
			}
			key, value, found := strings.Cut(line, ":")
			if !found || !regexp.MustCompile(`^[a-z_-]+$`).MatchString(key) {
				continue
			}
			f[key] = strings.TrimPrefix(value, " ")
			last = key
		}
		name := f["pkgname"]
		version := ""
		if len(f["pkgver"]) > len(name)+1 {
			version = f["pkgver"][len(name)+1:]
		}
		records = append(records, []string{
			name, version, f["repository"], mib(f["installed_size"]), f["license"],
			f["homepage"], versions.ReplaceAllString(f["run_depends"], ""), f["short_desc"],
		})
	}
	return records, failed
}

func (b *void) Version(names []string) (Records, error) {
	var records Records
	var failed error
	for _, pkg := range names {
		out, _ := quiet("xbps-query", "-p", "pkgver", pkg)
		pkgver := strings.TrimSpace(out)
		if pkgver == "" {
			notInstalled(pkg)
			failed = Status(1)
			continue
		}
		name, version := splitPkgver(pkgver)
		records = append(records, []string{name, version})
	}
	return records, failed
}

func (b *void) Files(names []string) (Records, error) {
	var records Records
	var failed error
	for _, pkg := range names {
		if out, _ := quiet("xbps-query", "-p", "pkgver", pkg); strings.TrimSpace(out) == "" {
			notInstalled(pkg)
			failed = Status(1)
			continue
		}
		found, err := eachFiles([]string{pkg}, "xbps-query", "-f")
		if err != nil {
			failed = err
		}
		records = append(records, found...)
	}
	return records, failed
}

// Owner reads xbps-query -o: "name-version: path".
func (b *void) Owner(path string) (Records, error) {
	out, err := query("xbps-query", "-o", path)
	var records Records
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		name, version := splitPkgver(strings.TrimSuffix(f[0], ":"))
		records = append(records, []string{f[1], name, version})
	}
	if out == "" && err == nil {
		err = Status(1)
	}
	return records, err
}

// withoutVersion drops each pkgver's "-version".
func withoutVersion(pkgvers []string) []string {
	var names []string
	for _, pkgver := range pkgvers {
		if cut := strings.LastIndex(pkgver, "-"); cut > 0 {
			pkgver = pkgver[:cut]
		}
		names = append(names, pkgver)
	}
	return names
}

// InstalledVersions reads xbps-query -l: "ii name-version description".
func (b *void) InstalledVersions() (Records, error) {
	out, err := query("xbps-query", "-l")
	var records Records
	for _, pkgver := range fieldsWith(out, 1) {
		name, version := splitPkgver(pkgver)
		records = append(records, []string{name, version})
	}
	return records, err
}

func (b *void) Installed() []string {
	out, _ := quiet("xbps-query", "-l")
	return uniqueSorted(withoutVersion(fieldsWith(out, 1)))
}

func (b *void) Available() []string {
	return cachedNames(b.env.Cache, "void", func() []string {
		out, _ := quiet("xbps-query", "-Rs", "")
		return withoutVersion(fieldsWith(out, 1))
	})
}

func (b *void) Upgradable() []string {
	out, _ := quiet("xbps-install", "-un")
	var names []string
	for _, pkgver := range fieldsWith(out, 0) {
		name, _ := splitPkgver(pkgver)
		names = append(names, name)
	}
	return names
}

func (b *void) Has(name string) bool {
	_, ok := quiet("xbps-query", "-R", name)
	return ok
}

func (b *void) Clean(r *system.Runner, p CleanOptions) error {
	if err := r.RunRoot("xbps-remove", "-O"); err != nil {
		return err
	}
	if p.All {
		return r.RunRoot("sh", "-c", "rm -f /var/cache/xbps/*.xbps /var/cache/xbps/*.sig*")
	}
	return nil
}

func (b *void) Autoremove(r *system.Runner) error { return r.RunRoot("xbps-remove", "-o") }
