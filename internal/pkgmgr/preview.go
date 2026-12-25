package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// The previews read each package manager's own dry run, as the user, and
// the size and description from Info where the dry run has none; only
// Arch fills the repository, as search does.

// withDetails fills each row's size, when empty, and description from
// Info: rows of name, version, repository, size, and download size, or
// fewer; it returns name, version, repository, size, description, and
// download size.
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
		previewed[i] = []string{row[0], at(row, 1), at(row, 2), size, at(d, 7), at(row, 4)}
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
	args := []string{"pacman", "-Sp", "--print-format", "%n\t%v\t%r\t\t%s"}
	if !o.Reinstall {
		args = append(args, "--needed")
	}
	out, err := silent(append(args, names...)...)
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
		rows = append(rows, []string{p.Name, p.Version, "aur", "", p.Description, ""})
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
	out, err := silent(append([]string{"xbps-install", flags}, names...)...)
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
		rows = append(rows, []string{name, version, "", f[4], f[5]})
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
	out, err := silent(append(args, names...)...)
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
	return parseDnfSections(out, "Installing", "Upgrading", "Reinstalling")
}

// parseDnfSections returns the packages, name and version, under the
// sections of a dnf transaction that start with any of the prefixes.
func parseDnfSections(out string, prefixes ...string) Records {
	var rows Records
	adding := false
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Transaction Summary"):
			return rows
		case strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(line, " "):
			section := strings.TrimSuffix(trimmed, ":")
			adding = false
			for _, prefix := range prefixes {
				adding = adding || strings.HasPrefix(section, prefix)
			}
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
	out, err := silent(append(args, names...)...)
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

// installedRows returns the installed packages of the names, by name, as
// Inventory gives them: name, version, repository, size, explicit, and
// description; the others are left out quietly, for the command after the
// preview to report.
func installedRows(b Backend, names []string) (Records, error) {
	if len(names) == 0 {
		return nil, nil
	}
	records, err := b.Inventory(nil)
	if err != nil && len(records) == 0 {
		return nil, err
	}
	byName := map[string][]string{}
	for _, record := range records {
		byName[record[0]] = record
	}
	var rows Records
	for _, name := range uniqueSorted(names) {
		if record, ok := byName[name]; ok {
			rows = append(rows, record)
		}
	}
	return rows, nil
}

// upgradeRows returns the rows of upgrades, name and new version, as
// Inventory gives them, with the new version, the repository, size, and
// description from Info, and then the download size.
func upgradeRows(b Backend, upgrades Records) Records {
	if len(upgrades) == 0 {
		return nil
	}
	names := make([]string, len(upgrades))
	for i, u := range upgrades {
		names[i] = u[0]
	}
	explicit := map[string]string{}
	if installed, _ := b.Inventory(names); installed != nil {
		for _, record := range installed {
			explicit[record[0]] = record[4]
		}
	}
	detailed := withDetails(b, upgrades)
	rows := make(Records, len(detailed))
	for i, d := range detailed {
		rows[i] = []string{d[0], d[1], d[2], d[3], explicit[d[0]], d[4], d[5]}
	}
	return rows
}

// PreviewRemove asks pacman -Rsp, and with cascade -Rscp, for the
// packages it would remove.
func (b *arch) PreviewRemove(names []string, cascade bool) (Records, error) {
	flags := "-Rsp"
	if cascade {
		flags = "-Rscp"
	}
	out, err := silent(append([]string{"pacman", flags, "--print-format", "%n"}, names...)...)
	if err != nil {
		return nil, err
	}
	return installedRows(b, lines(out))
}

// PreviewPrune asks pacman -Rsp for what removing the orphans removes.
func (b *arch) PreviewPrune() (Records, error) {
	out, _ := quiet("pacman", "-Qdtq")
	orphans := lines(out)
	if len(orphans) == 0 {
		return nil, nil
	}
	return b.PreviewRemove(orphans, false)
}

// PreviewUpgrade reads checkupdates, which syncs a copy of the sync
// databases as the user, so that nothing is synced without upgrading;
// "name old -> new" a line, and none when it exits 2; the AUR's are those
// with a newer version in its dump.
func (b *arch) PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error) {
	// The AUR's, asked over the network while checkupdates syncs.
	aurRows := make(chan Records, 1)
	go func() {
		if !o.Builds {
			aurRows <- nil
			return
		}
		aurRows <- b.aurUpgradeRows()
	}()
	var rows Records
	if o.Repos {
		out, err := silent("checkupdates")
		if status, ok := err.(Status); err != nil && !(ok && status == 2) {
			<-aurRows
			return nil, err
		}
		var upgrades Records
		for _, line := range lines(out) {
			if f := strings.Fields(line); len(f) >= 4 && f[2] == "->" {
				upgrades = append(upgrades, []string{f[0], f[3]})
			}
		}
		if fresh, ok := b.checkupRows(upgrades); ok {
			rows = fresh
		} else {
			rows = upgradeRows(b, upgrades)
		}
	}
	rows = append(rows, <-aurRows...)
	// The repository and install reason, as ls gives them.
	if current, _ := b.Inventory(nil); current != nil {
		byName := map[string][]string{}
		for _, record := range current {
			byName[record[0]] = record
		}
		for _, row := range rows {
			if record, ok := byName[row[0]]; ok {
				row[2], row[4] = record[2], record[4]
			}
		}
	}
	return rows, nil
}

// aurUpgradeRows returns the foreign packages with a newer version in the
// AUR's dump, with their latest versions and descriptions from the AUR's
// API, else the dump's.
func (b *arch) aurUpgradeRows() Records {
	foreign, _ := quiet("pacman", "-Qm")
	installed := map[string]string{}
	for _, line := range lines(foreign) {
		if f := strings.Fields(line); len(f) >= 2 {
			installed[f[0]] = f[1]
		}
	}
	upgrades := b.aurUpgrades(installed)
	names := make([]string, len(upgrades))
	for i, u := range upgrades {
		names[i] = u[0]
	}
	latest := map[string]aurPackage{}
	for _, p := range b.aur.Info(names) {
		latest[p.Name] = p
	}
	rows := make(Records, 0, len(upgrades))
	for _, u := range upgrades {
		version, description := u[1], u[2]
		if p, ok := latest[u[0]]; ok {
			version, description = p.Version, p.Description
		}
		rows = append(rows, []string{u[0], version, "aur", "", "", description, ""})
	}
	return rows
}

// checkupRows reads the upgrades checkupdates found, names and new
// versions, in the database it synced, CHECKUPDATES_DB or its default:
// pacman -Sup for the whole transaction, with the new dependencies the
// upgrades pull in, and their download sizes, while -Si gives the
// repositories, installed sizes, and descriptions of the new versions. ok
// is false when pacman cannot read it.
func (b *arch) checkupRows(upgrades Records) (Records, bool) {
	if len(upgrades) == 0 {
		return nil, true
	}
	db := os.Getenv("CHECKUPDATES_DB")
	if db == "" {
		dir := os.Getenv("TMPDIR")
		if dir == "" {
			dir = "/tmp"
		}
		db = filepath.Join(dir, fmt.Sprintf("checkup-db-%d", os.Getuid()))
	}
	pacman := []string{"pacman", "--dbpath", db, "--logfile", "/dev/null"}
	names := make([]string, len(upgrades))
	for i, u := range upgrades {
		names[i] = u[0]
	}
	// The transaction, which takes pacman a while to solve, alongside -Si.
	transaction := make(chan Records, 1)
	go func() {
		out, err := silent(append(append(pacman, "-Sup", "--print-format", "%n\t%v\t%r\t%s"), names...)...)
		if err != nil {
			transaction <- nil
			return
		}
		transaction <- tabbed(out)
	}()
	info := map[string]map[string]string{}
	describe := func(names []string) bool {
		out, err := silent(append(append(pacman, "-Si"), names...)...)
		for _, fields := range pacmanBlocks(out) {
			if _, seen := info[fields["Name"]]; !seen {
				info[fields["Name"]] = fields
			}
		}
		return err == nil
	}
	if !describe(names) {
		<-transaction
		return nil, false
	}
	upgrading := map[string]bool{}
	for _, name := range names {
		upgrading[name] = true
	}
	all := <-transaction
	if all == nil {
		all = upgrades // without the transaction, the upgrades alone
	}
	var added []string
	for _, t := range all {
		if !upgrading[t[0]] {
			added = append(added, t[0])
		}
	}
	if len(added) > 0 {
		describe(added)
	}
	rows := make(Records, 0, len(all))
	for _, t := range all {
		f := info[t[0]]
		explicit := ""
		if !upgrading[t[0]] {
			explicit = "no" // a new dependency
		}
		download := at(t, 3)
		if download == "" {
			download = bytesOf(f["Download Size"])
		}
		rows = append(rows, []string{t[0], t[1], f["Repository"], bytesOf(f["Installed Size"]), explicit,
			f["Description"], download})
	}
	return rows, true
}

// UpgradeBuilds asks the AUR helper to upgrade the AUR's packages, and the
// -git ones whose repositories have new commits, which no preview can know;
// it asks itself. Without a helper there is nothing to build them with,
// which only matters in an upgrade of the builds alone.
func (b *arch) UpgradeBuilds(r *system.Runner) error {
	if helper := b.helper(); helper != "" {
		return r.Run(helper, "-Sua", "--devel")
	}
	return nil
}

// xbpsRemoved returns the packages an xbps-remove -n dry run would remove:
// "pkgver remove ..." a line.
func xbpsRemoved(out string) []string {
	var names []string
	for _, line := range lines(out) {
		if f := strings.Fields(line); len(f) >= 2 && f[1] == "remove" {
			names = append(names, voidName(f[0]))
		}
	}
	return names
}

// PreviewRemove reads xbps-remove -Rn, with the dependents as Remove
// adds them.
func (b *void) PreviewRemove(names []string, cascade bool) (Records, error) {
	if cascade {
		names = append(names, Cascade(b, names)...)
	}
	out, err := silent(append([]string{"xbps-remove", "-Rn"}, names...)...)
	if err != nil {
		return nil, err
	}
	return installedRows(b, xbpsRemoved(out))
}

// PreviewPrune reads xbps-remove -on.
func (b *void) PreviewPrune() (Records, error) {
	out, err := silent("xbps-remove", "-on")
	if err != nil {
		return nil, err
	}
	return installedRows(b, xbpsRemoved(out))
}

// PreviewUpgrade reads xbps-install -Mun, which reads the repositories'
// indexes into memory, as the user, without syncing them.
func (b *void) PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error) {
	out, err := silent("xbps-install", "-Mun")
	if err != nil {
		return nil, err
	}
	return upgradeRows(b, parseXbpsDryRun(out)), nil
}

var aptRemv = regexp.MustCompile(`^Remv (\S+)`)

// aptRemoved returns the packages an apt-get -s simulation would remove:
// "Remv name [version]" a line.
func aptRemoved(out string) []string {
	var names []string
	for _, line := range lines(out) {
		if m := aptRemv.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// PreviewRemove reads apt-get -s remove --autoremove.
func (b *debian) PreviewRemove(names []string, cascade bool) (Records, error) {
	out, err := silent(append([]string{"apt-get", "-s", "remove", "--autoremove"}, names...)...)
	if err != nil {
		return nil, err
	}
	return installedRows(b, aptRemoved(out))
}

// PreviewPrune reads apt-get -s autoremove.
func (b *debian) PreviewPrune() (Records, error) {
	out, err := silent("apt-get", "-s", "autoremove")
	if err != nil {
		return nil, err
	}
	return installedRows(b, aptRemoved(out))
}

// PreviewUpgrade syncs the package lists, as root, as Upgrade does first,
// then reads apt-get -s upgrade; Upgrade then does not sync them again.
func (b *debian) PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error) {
	if err := r.RunRoot("apt-get", "update"); err != nil {
		return nil, err
	}
	b.synced = true
	out, err := silent("apt-get", "-s", "upgrade")
	if err != nil {
		return nil, err
	}
	return upgradeRows(b, parseAptSimulation(out)), nil
}

// dnfPreview runs a dnf command with --assumeno, which prints the
// transaction and declines, exiting 1: the packages under the sections
// starting with any of the prefixes, or none for "Nothing to do".
func dnfPreview(args []string, prefixes ...string) (Records, error) {
	out, _ := quiet(append(append([]string{"dnf"}, args...), "--assumeno")...)
	rows := parseDnfSections(out, prefixes...)
	if len(rows) == 0 && !strings.Contains(out, "Nothing to do") {
		return nil, Status(1)
	}
	return rows, nil
}

func dnfNames(rows Records) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row[0]
	}
	return names
}

// PreviewRemove reads dnf remove's transaction.
func (b *fedora) PreviewRemove(names []string, cascade bool) (Records, error) {
	rows, err := dnfPreview(append([]string{"remove"}, names...), "Removing")
	if err != nil {
		return nil, err
	}
	return installedRows(b, dnfNames(rows))
}

// PreviewPrune reads dnf autoremove's transaction.
func (b *fedora) PreviewPrune() (Records, error) {
	rows, err := dnfPreview([]string{"autoremove"}, "Removing")
	if err != nil {
		return nil, err
	}
	return installedRows(b, dnfNames(rows))
}

// PreviewUpgrade reads dnf upgrade --refresh's transaction.
func (b *fedora) PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error) {
	rows, err := dnfPreview([]string{"upgrade", "--refresh"}, "Upgrading", "Installing")
	if err != nil {
		return nil, err
	}
	return upgradeRows(b, rows), nil
}

// PreviewRemove returns the names, with the dependents as Remove adds
// them; pkg_delete -a may then delete more, which it cannot preview.
func (b *openbsd) PreviewRemove(names []string, cascade bool) (Records, error) {
	if cascade {
		names = append(names, Cascade(b, names)...)
	}
	return installedRows(b, names)
}

// PreviewPrune: pkg_delete -a has no preview to read.
func (b *openbsd) PreviewPrune() (Records, error) { return nil, Status(1) }

// PreviewUpgrade: pkg_add -u has no preview to read.
func (b *openbsd) PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error) {
	return nil, Status(1)
}
