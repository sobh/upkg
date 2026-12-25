package pkgmgr

import (
	"regexp"
	"strings"
)

// The previews read each package manager's own dry run, as the user, and
// the size and description from Info where the dry run has none; only
// Arch fills the repository, as search does.

// withDetails fills each row's size, when empty, and description from
// Info: rows of name, version, repository, and size, or fewer.
func withDetails(b Backend, rows Records) Records {
	if len(rows) == 0 {
		return rows
	}
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row[0]
	}
	info, _ := b.Info(names)
	details := map[string][]string{}
	for _, record := range info {
		if _, seen := details[record[0]]; !seen {
			details[record[0]] = record
		}
	}
	previewed := make(Records, len(rows))
	for i, row := range rows {
		d := details[row[0]]
		size := at(row, 3)
		if size == "" {
			size = at(d, 3)
		}
		previewed[i] = []string{row[0], at(row, 1), at(row, 2), size, at(d, 7)}
	}
	return previewed
}

// at returns a record's field i, or "" when it has fewer.
func at(record []string, i int) string {
	if i < len(record) {
		return record[i]
	}
	return ""
}

// Preview asks pacman -Sp for the packages it would install, with
// --needed unless reinstalling.
func (b *arch) Preview(names []string, o InstallOptions) (Records, error) {
	args := []string{"pacman", "-Sp", "--print-format", "%n\t%v\t%r"}
	if !o.Reinstall {
		args = append(args, "--needed")
	}
	out, err := query(append(args, names...)...)
	if err != nil {
		return nil, err
	}
	return withDetails(b, tabbed(out)), nil
}

// PreviewAUR returns the AUR packages themselves, from the AUR's API: the
// helper builds them, and their dependencies, after asking itself.
func (b *arch) PreviewAUR(names []string) Records {
	var rows Records
	for _, p := range b.aur.Info(names) {
		rows = append(rows, []string{p.Name, p.Version, "aur", "", p.Description})
	}
	return rows
}

// Preview reads xbps-install -n: "pkgver action arch repository
// installed-size download-size" a line.
func (b *void) Preview(names []string, o InstallOptions) (Records, error) {
	flags := "-n"
	if o.Reinstall {
		flags = "-nf"
	}
	out, err := query(append([]string{"xbps-install", flags}, names...)...)
	if err != nil {
		return nil, err
	}
	return withDetails(b, parseXbpsDryRun(out)), nil
}

func parseXbpsDryRun(out string) Records {
	var rows Records
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) < 6 || f[1] == "remove" || f[1] == "configure" || f[1] == "hold" {
			continue
		}
		name, version := splitPkgver(f[0])
		rows = append(rows, []string{name, version, "", f[4]})
	}
	return rows
}

// Preview reads apt-get -s install, which simulates as the user: an "Inst
// name [old] (version release [arch])" line a package.
func (b *debian) Preview(names []string, o InstallOptions) (Records, error) {
	args := []string{"apt-get", "-s", "install"}
	if o.Reinstall {
		args = append(args, "--reinstall")
	}
	out, err := query(append(args, names...)...)
	if err != nil {
		return nil, err
	}
	return withDetails(b, parseAptSimulation(out)), nil
}

var aptInst = regexp.MustCompile(`^Inst (\S+) (?:\[[^]]*\] )?\((\S+)`)

func parseAptSimulation(out string) Records {
	var rows Records
	for _, line := range lines(out) {
		if m := aptInst.FindStringSubmatch(line); m != nil {
			rows = append(rows, []string{m[1], m[2]})
		}
	}
	return rows
}

// Preview reads dnf's transaction table, which --assumeno prints before
// it declines: the package lines under Installing, Upgrading, and
// Reinstalling, and their dependencies. dnf exits 1 when it declines, so
// without a table, only its "Nothing to do" is no package.
func (b *fedora) Preview(names []string, o InstallOptions) (Records, error) {
	verb := "install"
	if o.Reinstall {
		verb = "reinstall"
	}
	out, _ := quiet(append([]string{"dnf", verb, "--assumeno"}, names...)...)
	rows := parseDnfTransaction(out)
	if len(rows) == 0 && !strings.Contains(out, "Nothing to do") {
		return nil, Status(1)
	}
	return withDetails(b, rows), nil
}

func parseDnfTransaction(out string) Records {
	var rows Records
	adding := false
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Transaction Summary"):
			return rows
		case strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(line, " "):
			section := strings.TrimSuffix(trimmed, ":")
			adding = strings.HasPrefix(section, "Installing") || strings.HasPrefix(section, "Upgrading") ||
				strings.HasPrefix(section, "Reinstalling")
		case adding && strings.HasPrefix(line, " "):
			// dnf5 lists the version an upgrade replaces under it.
			if f := strings.Fields(line); len(f) >= 4 && f[0] != "replacing" {
				rows = append(rows, []string{f[0], f[2]})
			}
		}
	}
	return rows
}

// Preview reads pkg_add -n: a "name-version: ok" line a package, a
// dependency after the packages that need it and a colon.
func (b *openbsd) Preview(names []string, o InstallOptions) (Records, error) {
	args := []string{"pkg_add", "-n"}
	if o.Reinstall {
		args = append(args, "-r", "-D", "installed")
	}
	out, err := query(append(args, names...)...)
	if err != nil {
		return nil, err
	}
	return withDetails(b, parsePkgAddDryRun(out)), nil
}

func parsePkgAddDryRun(out string) Records {
	var rows Records
	seen := map[string]bool{}
	for _, line := range lines(out) {
		if !strings.HasSuffix(line, ": ok") {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(line, ": ok"), ":")
		pkgver := strings.TrimSpace(parts[len(parts)-1])
		if seen[pkgver] {
			continue
		}
		seen[pkgver] = true
		name, version := splitPkgver(pkgver)
		rows = append(rows, []string{name, version})
	}
	return rows
}
