package pkgmgr

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// fedora is Fedora and its relatives: dnf and rpm.
type fedora struct{ env Env }

func (b *fedora) Install(r *system.Runner, names []string, reinstall bool) error {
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

func (b *fedora) Remove(r *system.Runner, names []string) error {
	return r.RunRoot(append([]string{"dnf", "remove"}, names...)...)
}

func (b *fedora) Upgrade(r *system.Runner) error {
	return r.RunRoot("dnf", "upgrade", "--refresh")
}

// Search asks dnf repoquery for the packages whose names have the term:
// with real tabs, as dnf5 prints \t as it is.
func (b *fedora) Search(term string) (Records, error) {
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

func (b *fedora) Info(names []string) (Records, error) {
	out, err := query(append([]string{"dnf", "repoquery", "--quiet", "--latest-limit", "1", "--qf",
		"%{name}\t%{version}-%{release}\t%{repoid}\t%{installsize}\t%{license}\t%{url}\t\t%{summary}\n"},
		names...)...)
	records := tabbed(out)
	for _, f := range records {
		if len(f) > 3 && f[3] != "" {
			if bytes, err := strconv.ParseFloat(f[3], 64); err == nil {
				f[3] = fmt.Sprintf("%.2f MiB", bytes/1048576)
			}
		}
	}
	if out == "" && err == nil {
		err = Status(1)
	}
	return records, err
}

func (b *fedora) Version(names []string) (Records, error) {
	out, err := query(append([]string{"rpm", "-q", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n"}, names...)...)
	var records Records
	for _, f := range tabbed(out) {
		// rpm prints "package x is not installed" on stdout: it goes to
		// stderr, as a message, not a record.
		if len(f) == 2 {
			records = append(records, f)
		} else {
			fmt.Fprintln(os.Stderr, strings.Join(f, "\t"))
		}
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

func (b *fedora) Installed() []string {
	out, _ := quiet("rpm", "-qa", "--qf", "%{NAME}\n")
	return uniqueSorted(lines(out))
}

func (b *fedora) Available() []string {
	return cachedNames(b.env.Cache, "fedora", func() []string {
		out, _ := quiet("dnf", "repoquery", "--quiet", "--qf", "%{name}\n")
		return lines(out)
	})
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
	out, _ := quiet("dnf", "repoquery", "--quiet", "--", name)
	return strings.TrimSpace(out) != ""
}

func (b *fedora) Prune(r *system.Runner, p PruneOptions) error {
	return r.RunRoot("dnf", "clean", "packages")
}

func (b *fedora) Autoremove(r *system.Runner) error { return r.RunRoot("dnf", "autoremove") }
