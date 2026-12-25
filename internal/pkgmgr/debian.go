package pkgmgr

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// debian is Debian and its derivatives: apt and dpkg.
type debian struct {
	env    Env
	synced bool // whether PreviewUpgrade synced the package lists
}

// Install installs with apt-get; as dependencies, apt-mark auto then marks
// those that were not installed before.
func (b *debian) Install(r *system.Runner, names []string, o InstallOptions) error {
	marked := newOnes(b, names, o.AsDeps)
	args := []string{"apt-get", "install"}
	if o.Reinstall {
		args = append(args, "--reinstall")
	}
	if err := r.RunRoot(append(args, names...)...); err != nil || len(marked) == 0 {
		return err
	}
	return r.RunRoot(append([]string{"apt-mark", "auto"}, marked...)...)
}

// Mark marks with apt-mark: auto, or manual.
func (b *debian) Mark(r *system.Runner, names []string, asDeps bool) error {
	mark := "manual"
	if asDeps {
		mark = "auto"
	}
	return r.RunRoot(append([]string{"apt-mark", mark}, names...)...)
}

// Remove removes with apt-get, which removes the packages that depend on
// them too, cascade or not, after asking.
func (b *debian) Remove(r *system.Runner, names []string, cascade bool) error {
	return r.RunRoot(append([]string{"apt-get", "remove", "--autoremove"}, names...)...)
}

// Upgrade syncs the package lists, unless PreviewUpgrade did, and upgrades.
func (b *debian) Upgrade(r *system.Runner, o UpgradeOptions) error {
	if !b.synced {
		if err := r.RunRoot("apt-get", "update"); err != nil {
			return err
		}
	}
	return r.RunRoot(yesIf(o.Confirmed, "apt-get", "upgrade")...)
}

// Search reads apt-cache search: "name - description"; it has no
// versions.
func (b *debian) Search(term string) (Records, error) {
	out, err := query("apt-cache", "search", term)
	installed := map[string]bool{}
	for _, name := range b.Installed() {
		installed[name] = true
	}
	var records Records
	for _, line := range lines(out) {
		_, description, _ := strings.Cut(line, " - ")
		name := strings.Fields(line)[0]
		yes := "no"
		if installed[name] {
			yes = "yes"
		}
		records = append(records, []string{name, "", "", yes, description})
	}
	return records, err
}

// Info reads the index, when it is current, else apt-cache show.
func (b *debian) Info(names []string) (Records, error) {
	return indexInfo(b.env.Cache, names, b.aptInfo)
}

// aptInfo reads apt-cache show's blocks of "Field: value" lines; the first
// of a field wins, and translated descriptions count as Description.
func (b *debian) aptInfo(names []string) (Records, error) {
	out, err := query(append([]string{"apt-cache", "show", "--no-all-versions"}, names...)...)
	var records Records
	f := map[string]string{}
	parens := regexp.MustCompile(` \([^)]*\)`)
	field := regexp.MustCompile(`^[A-Za-z-]+:`)
	flush := func() {
		if f["Package"] != "" {
			size := ""
			if kib, err := strconv.ParseInt(f["Installed-Size"], 10, 64); err == nil && kib > 0 {
				size = strconv.FormatInt(kib*1024, 10)
			}
			depends := strings.ReplaceAll(parens.ReplaceAllString(f["Depends"], ""), ", ", " ")
			records = append(records, []string{
				f["Package"], f["Version"], "", size, "", f["Homepage"], depends, f["Description"],
			})
		}
		f = map[string]string{}
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			flush()
			continue
		}
		if !field.MatchString(line) {
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		if strings.HasPrefix(key, "Description-") {
			key = "Description"
		}
		if _, seen := f[key]; !seen {
			f[key] = strings.TrimPrefix(value, " ")
		}
	}
	flush()
	return records, err
}

// Inventory reads dpkg-query, whose sizes are in KiB, and apt-mark
// showmanual for the packages installed by name; the repository is left
// empty, as search leaves it.
func (b *debian) Inventory(names []string) (Records, error) {
	out, err := query("dpkg-query", "-W", "-f",
		"${db:Status-Status}\t${Package}\t${Version}\t${Installed-Size}\t${binary:Summary}\n")
	manual, _ := quiet("apt-mark", "showmanual")
	explicit := setOf(lines(manual))
	var records Records
	for _, f := range tabbed(out) {
		if len(f) < 5 || f[0] != "installed" {
			continue
		}
		size := ""
		if kib, convErr := strconv.ParseInt(f[3], 10, 64); convErr == nil {
			size = strconv.FormatInt(kib*1024, 10)
		}
		records = append(records, []string{f[1], f[2], "", size, explicitly(explicit, f[1]), f[4]})
	}
	picked, pickErr := pick(records, names)
	if err == nil {
		err = pickErr
	}
	return picked, err
}

func (b *debian) Files(names []string) (Records, error) {
	return eachFiles(names, "dpkg", "-L")
}

// Owner reads dpkg -S: "package, package: path"; diversions are skipped.
func (b *debian) Owner(path string) (Records, error) {
	out, err := query("dpkg", "-S", path)
	var records Records
	for _, line := range lines(out) {
		if strings.HasPrefix(line, "diversion") {
			continue
		}
		packages, file, _ := strings.Cut(line, ": ")
		for _, owning := range strings.Fields(strings.ReplaceAll(packages, ",", " ")) {
			version, _ := quiet("dpkg-query", "-W", "-f", "${Version}", owning)
			records = append(records, []string{file, owning, version})
		}
	}
	return records, err
}

// Installed leaves out the packages removed with their config files left.
func (b *debian) Installed() []string {
	out, _ := quiet("dpkg-query", "-W", "-f", "${db:Status-Status}\t${Package}\n")
	var names []string
	for _, line := range lines(out) {
		if status, name, ok := strings.Cut(line, "\t"); ok && status == "installed" {
			names = append(names, name)
		}
	}
	return uniqueSorted(names)
}

func (b *debian) Available() []string { return b.AvailableWith("") }

// AvailableWith returns the installable names that start with a prefix:
// from the index, else from the package manager.
func (b *debian) AvailableWith(prefix string) []string {
	if names, ok := indexAvailable(b.env.Cache, prefix); ok {
		return names
	}
	return withPrefix(b.listAvailable(), prefix)
}

// listAvailable asks the package manager for the installable names.
func (b *debian) listAvailable() []string {
	out, _ := quiet("apt-cache", "pkgnames")
	return lines(out)
}

func (b *debian) Upgradable() []string {
	out, _ := quiet("apt", "list", "--upgradable")
	var names []string
	for _, line := range lines(out) {
		if name, _, found := strings.Cut(line, "/"); found {
			names = append(names, name)
		}
	}
	return names
}

func (b *debian) Has(name string) bool {
	if has, ok := indexHas(b.env.Cache, name); ok {
		return has
	}
	_, ok := quiet("apt-cache", "show", "--", name)
	return ok
}

func (b *debian) Clean(r *system.Runner, p CleanOptions) error {
	if p.All {
		return r.RunRoot("apt-get", "clean")
	}
	return r.RunRoot("apt-get", "autoclean")
}

func (b *debian) Autoremove(r *system.Runner) error { return r.RunRoot("apt-get", "autoremove") }

// tabbed splits each line at its tabs.
func tabbed(out string) Records {
	var records Records
	for _, line := range lines(out) {
		records = append(records, strings.Split(line, "\t"))
	}
	return records
}
