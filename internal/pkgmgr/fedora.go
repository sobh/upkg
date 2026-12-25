package pkgmgr

import (
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// fedora is Fedora and its relatives: dnf and rpm.
type fedora struct{ env Env }

// Install installs with dnf; as dependencies, dnf mark dependency then
// marks those that were not installed before.
func (b *fedora) Install(r *system.Runner, names []string, o InstallOptions) error {
	marked := newOnes(b, names, o.AsDeps)
	if err := b.install(r, names, o.Reinstall); err != nil || len(marked) == 0 {
		return err
	}
	return r.RunRoot(append([]string{"dnf", "mark", "dependency"}, marked...)...)
}

func (b *fedora) install(r *system.Runner, names []string, reinstall bool) error {
	if !reinstall {
		return r.RunRoot(append([]string{"dnf", "install"}, names...)...)
	}
	// dnf reinstall takes only installed packages, so the others are
	// installed.
	var installed, missing []string
	for _, name := range names {
		if _, ok := quiet("rpm", "-q", name); ok {
			installed = append(installed, name)
		} else {
			missing = append(missing, name)
		}
	}
	if len(installed) > 0 {
		if err := r.RunRoot(append([]string{"dnf", "reinstall"}, installed...)...); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		return r.RunRoot(append([]string{"dnf", "install"}, missing...)...)
	}
	return nil
}

// Mark marks with dnf mark: dependency, or user.
func (b *fedora) Mark(r *system.Runner, names []string, asDeps bool) error {
	reason := "user"
	if asDeps {
		reason = "dependency"
	}
	return r.RunRoot(append([]string{"dnf", "mark", reason}, names...)...)
}

// Remove removes with dnf, which removes the packages that depend on them
// too, cascade or not, after asking.
func (b *fedora) Remove(r *system.Runner, names []string, cascade bool) error {
	return r.RunRoot(append([]string{"dnf", "remove"}, names...)...)
}

func (b *fedora) Upgrade(r *system.Runner, o UpgradeOptions) error {
	return r.RunRoot(yesIf(o.Confirmed, "dnf", "upgrade", "--refresh")...)
}

// Search asks dnf repoquery for the packages whose names have the term:
// with real tabs, as dnf5 prints \t as it is.
// Search reads the index, when it is current, as dnf repoquery '*term*'
// does: the names that match it; else asks it.
func (b *fedora) Search(term string) (Records, error) {
	if records, ok := b.searchIndex(term); ok {
		return records, nil
	}
	out, err := query("dnf", "repoquery", "--quiet", "--latest-limit", "1",
		"--qf", "%{name}\t%{version}-%{release}\t%{repoid}\t%{summary}\n", "*"+term+"*")
	installed := map[string]bool{}
	for _, name := range b.Installed() {
		installed[name] = true
	}
	var records Records
	for _, f := range tabbed(out) {
		if len(f) < 4 {
			continue
		}
		yes := "no"
		if installed[f[0]] {
			yes = "yes"
		}
		records = append(records, []string{f[0], f[1], f[2], yes, f[3]})
	}
	return records, err
}

// Info reads the index, when it is current, else dnf repoquery.
func (b *fedora) Info(names []string) (Records, error) {
	return indexInfo(b.env.Cache, names, b.dnfInfo)
}

func (b *fedora) dnfInfo(names []string) (Records, error) {
	out, err := query(append([]string{"dnf", "repoquery", "--quiet", "--latest-limit", "1", "--qf",
		"%{name}\t%{version}-%{release}\t%{repoid}\t%{installsize}\t%{license}\t%{url}\t\t%{summary}\n"},
		names...)...)
	records := tabbed(out)
	for _, f := range records {
		if len(f) > 3 && f[3] == "0" {
			f[3] = "" // a meta package's
		}
	}
	if out == "" && err == nil {
		err = Status(1)
	}
	return records, err
}

func (b *fedora) Files(names []string) (Records, error) {
	return eachFiles(names, "rpm", "-ql")
}

func (b *fedora) Owner(path string) (Records, error) {
	out, err := query("rpm", "-qf", "--qf", path+"\t%{NAME}\t%{VERSION}-%{RELEASE}\n", path)
	var records Records
	for _, f := range tabbed(out) {
		if len(f) == 3 {
			records = append(records, f)
		}
	}
	return records, err
}

// Inventory reads rpm -qa, and dnf repoquery --userinstalled for the
// packages installed by name; the repository is left empty, as search
// leaves it.
func (b *fedora) Inventory(names []string) (Records, error) {
	out, err := query("rpm", "-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\t%{SIZE}\t%{SUMMARY}\n")
	user, _ := quiet("dnf", "repoquery", "--userinstalled", "--qf", "%{name}\n")
	explicit := setOf(lines(user))
	var records Records
	for _, f := range tabbed(out) {
		if len(f) == 4 {
			records = append(records, []string{f[0], f[1], "", f[2], explicitly(explicit, f[0]), f[3]})
		}
	}
	picked, pickErr := pick(records, names)
	if err == nil {
		err = pickErr
	}
	return picked, err
}

func (b *fedora) Installed() []string {
	out, _ := quiet("rpm", "-qa", "--qf", "%{NAME}\n")
	return uniqueSorted(lines(out))
}

func (b *fedora) Available() []string { return b.AvailableWith("") }

// AvailableWith returns the installable names that start with a prefix:
// from the index, else from the package manager.
func (b *fedora) AvailableWith(prefix string) []string {
	if names, ok := indexAvailable(b.env.Cache, prefix); ok {
		return names
	}
	return withPrefix(b.listAvailable(), prefix)
}

// listAvailable asks the package manager for the installable names.
func (b *fedora) listAvailable() []string {
	out, _ := quiet("dnf", "repoquery", "--quiet", "--qf", "%{name}\n")
	return lines(out)
}

// Upgradable reads dnf list --upgrades: "name.arch version repository".
func (b *fedora) Upgradable() []string {
	out, _ := quiet("dnf", "list", "--upgrades", "--quiet")
	var names []string
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) >= 3 && strings.Contains(f[0], ".") {
			names = append(names, f[0][:strings.LastIndex(f[0], ".")])
		}
	}
	return names
}

func (b *fedora) Has(name string) bool {
	if has, ok := indexHas(b.env.Cache, name); ok {
		return has
	}
	out, _ := quiet("dnf", "repoquery", "--quiet", "--", name)
	return strings.TrimSpace(out) != ""
}

func (b *fedora) Clean(r *system.Runner, p CleanOptions) error {
	return r.RunRoot("dnf", "clean", "packages")
}

func (b *fedora) Autoremove(r *system.Runner) error { return r.RunRoot("dnf", "autoremove") }
