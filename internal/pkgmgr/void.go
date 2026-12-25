package pkgmgr

import (
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// void is Void Linux: xbps.
type void struct{ env Env }

// Install installs with xbps-install, -f to reinstall, -A as dependencies.
func (b *void) Install(r *system.Runner, names []string, o InstallOptions) error {
	flags := "-S"
	if o.Reinstall {
		flags += "f"
	}
	if o.AsDeps {
		flags += "A"
	}
	return r.RunRoot(append([]string{"xbps-install", flags}, names...)...)
}

// Remove removes with xbps-remove -R; with cascade, it removes the
// packages that depend on them too, which xbps-remove cannot find itself.
func (b *void) Remove(r *system.Runner, names []string, cascade bool) error {
	if cascade {
		names = append(names, Cascade(b, names)...)
	}
	return r.RunRoot(append([]string{"xbps-remove", "-R"}, names...)...)
}

// Mark sets the packages' mode with xbps-pkgdb -m: auto, or manual.
func (b *void) Mark(r *system.Runner, names []string, asDeps bool) error {
	mode := "manual"
	if asDeps {
		mode = "auto"
	}
	return r.RunRoot(append([]string{"xbps-pkgdb", "-m", mode}, names...)...)
}

// Dependents reads xbps-query -X, each package's reverse dependencies.
func (b *void) Dependents(names []string) []string {
	wanted := setOf(names)
	var found []string
	for _, name := range names {
		out, _ := quiet("xbps-query", "-X", name)
		for _, pkgver := range lines(out) {
			if dependent := voidName(strings.TrimSpace(pkgver)); !wanted[dependent] {
				found = append(found, dependent)
			}
		}
	}
	return uniqueSorted(found)
}

// voidPkgver matches a name-version_revision.
var voidPkgver = regexp.MustCompile(`^(.+)-[^-]+_[0-9]+$`)

// voidName returns the name of a pkgver, or a name as it is.
func voidName(pkgver string) string {
	if m := voidPkgver.FindStringSubmatch(pkgver); m != nil {
		return m[1]
	}
	return pkgver
}

func (b *void) Upgrade(r *system.Runner, o UpgradeOptions) error {
	return r.RunRoot(yesIf(o.Confirmed, "xbps-install", "-Su")...)
}

// Search reads xbps-query -Rs: "[*] name-version  description", [*] when
// installed.
// Search reads the index, when it is current, as xbps-query -Rs does: the
// term in a package's pkgver or description, ignoring case; else asks it.
func (b *void) Search(term string) (Records, error) {
	if records, ok := b.searchIndex(term); ok {
		return records, nil
	}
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

// Info reads the index, when it is current, else xbps-query -R.
func (b *void) Info(names []string) (Records, error) {
	return indexInfo(b.env.Cache, names, b.xbpsInfo)
}

// xbpsInfo reads xbps-query -R's "key: value" lines, values continued on
// tab-indented lines.
func (b *void) xbpsInfo(names []string) (Records, error) {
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
			name, version, f["repository"], bytesOf(f["installed_size"]), f["license"],
			f["homepage"], versions.ReplaceAllString(f["run_depends"], ""), f["short_desc"],
		})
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

// xbpsPkgdb is xbps's package database.
var xbpsPkgdb = "/var/db/xbps/pkgdb-0.38.plist"

// Inventory reads xbps's package database, whose automatic-install is
// true for a dependency; the repository is left empty, as search leaves
// it.
func (b *void) Inventory(names []string) (Records, error) {
	f, err := os.Open(xbpsPkgdb)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	records, err := readPkgdb(f)
	if err != nil {
		return nil, err
	}
	return pick(records, names)
}

// readPkgdb reads the packages of an xbps pkgdb plist: a dict of package
// names, each a dict of its properties, some of them dicts and arrays.
func readPkgdb(r io.Reader) (Records, error) {
	dec := xml.NewDecoder(r)
	var records Records
	depth := 0 // of dicts and arrays: 1 in the packages, 2 in one's properties
	key := ""
	var props map[string]string
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return records, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			text.Reset()
			switch t.Name.Local {
			case "dict", "array":
				depth++
				if depth == 2 {
					props = map[string]string{}
				}
			case "true", "false":
				if depth == 2 && key != "" {
					props[key], key = t.Name.Local, ""
				}
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			switch t.Name.Local {
			case "dict", "array":
				if depth == 2 && props["pkgver"] != "" {
					name, version := splitPkgver(props["pkgver"])
					explicit := "yes"
					if props["automatic-install"] == "true" {
						explicit = "no"
					}
					records = append(records, []string{name, version, "", props["installed_size"],
						explicit, props["short_desc"]})
				}
				depth--
				if depth == 2 {
					key = "" // a property's dict or array ended
				}
			case "key":
				if depth == 2 {
					key = text.String()
				}
			case "string", "integer":
				if depth == 2 && key != "" {
					props[key], key = text.String(), ""
				}
			}
		}
	}
}

func (b *void) Installed() []string {
	out, _ := quiet("xbps-query", "-l")
	return uniqueSorted(withoutVersion(fieldsWith(out, 1)))
}

func (b *void) Available() []string { return b.AvailableWith("") }

// AvailableWith returns the installable names that start with a prefix:
// from the index, else from the package manager.
func (b *void) AvailableWith(prefix string) []string {
	if names, ok := indexAvailable(b.env.Cache, prefix); ok {
		return names
	}
	return withPrefix(b.listAvailable(), prefix)
}

// listAvailable asks the package manager for the installable names.
func (b *void) listAvailable() []string {
	out, _ := quiet("xbps-query", "-Rs", "")
	return withoutVersion(fieldsWith(out, 1))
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
	if has, ok := indexHas(b.env.Cache, name); ok {
		return has
	}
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
