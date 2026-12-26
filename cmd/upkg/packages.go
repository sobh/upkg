package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmap"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/recipe"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
)

// The query commands' fields, the same on every system.
var (
	popularityFields = []string{"arch_installs", "debian_installs", "aur_votes",
		"aur_popularity", "rank", "outdated"}
	searchFields = append(append([]string{"name", "version", "repository", "installed",
		"description"}, popularityFields...), "size", "origin", "worth")
	infoFields = append(append([]string{"name", "version", "repository", "size",
		"license", "url", "depends", "description", "source"}, popularityFields...), "origin", "worth")
	listFields = append(append([]string{"name", "version", "repository", "size", "explicit",
		"description"}, popularityFields...), "origin", "worth")
	filesFields = []string{"package", "path"}
	ownerFields = []string{"path", "package", "version"}
)

// aurBackend is a backend that installs from, and knows, the AUR.
type aurBackend interface {
	InstallAUR(r *system.Runner, names []string, o pkgmgr.InstallOptions) error
	// PreviewAUR returns the AUR packages: name, version, repository,
	// size, and description.
	PreviewAUR(names []string) pkgmgr.Records
	HasAUR(name string) bool
}

// backend returns this system's package manager.
func (a *app) backend() pkgmgr.Backend {
	if a.pm == nil {
		a.pm = pkgmgr.For(a.system, pkgmgr.Env{
			Settings: a.settings,
			Info:     a.ui.Info,
			LookPath: exec.LookPath,
			Cache:    a.cacheDir(),
		})
	}
	return a.pm
}

// failure prints an error and returns its exit code: a package manager's
// failed query keeps its status, a failed command is 3.
func (a *app) failure(err error) int {
	var status pkgmgr.Status
	var problem *pkgmgr.Problem
	var failed *system.Failed
	switch {
	case errors.As(err, &status):
		return int(status)
	case errors.As(err, &problem):
		a.ui.Error("%s", problem.Message)
		return problem.Code
	case errors.As(err, &failed):
		a.ui.Error("%s", failed.Error())
		return exitFailed
	case errors.Is(err, system.ErrNoRoot):
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	a.ui.Error("%v", err)
	return exitUnsupported
}

// packageMap returns the user's packages.map, read once; empty without
// one, and with a warning when it cannot be read.
func (a *app) packageMap() *pkgmap.Map {
	if a.pkgMap == nil {
		file := filepath.Join(a.listsDir(), "packages.map")
		m, err := pkgmap.Read(file)
		if err != nil {
			a.ui.Error("%v", err)
			m = pkgmap.New()
		}
		a.pkgMap = m
	}
	return a.pkgMap
}

// resolve returns the names of packages in a column, such as arch or aur:
// what packages.map's line says the name is there, else the system's own
// package or the AUR's of that name; it warns of names packages.map says
// are not there.
func (a *app) resolve(column string, packages []string) []string {
	m := a.packageMap()
	var words, missing []string
	for _, name := range packages {
		// A name with a line in packages.map is what the line says, never a
		// package of that name elsewhere: an Arch package has no AUR one,
		// and a field the line lacks is resolved from its project.
		if e := m.Find(name); e != nil {
			if column == "aur" && len(e.Get("arch").Names) > 0 {
				continue
			}
			v := e.Get(column)
			if !v.Resolved() {
				resolved, p := a.resolveField(e, column)
				if p != nil {
					continue
				}
				v = resolved
			}
			if v.Absent {
				missing = append(missing, name)
			}
			words = append(words, v.Names...)
			continue
		}
		if n := a.unknownName(name, column); n != "" {
			words = append(words, n)
		}
	}
	if len(missing) > 0 && column != "aur" {
		fmt.Fprintf(os.Stderr, "upkg: no %s package for: %s\n", column, strings.Join(missing, " "))
	}
	return words
}

// unknownName returns the name a package packages.map lacks has in a
// column: this system's own package of that name, else the AUR's, asked of
// the system and the AUR themselves; for another system, of Repology. Else
// Repology finds the project of an Arch package of that name, or of that
// name, and picks its package in the column. Without Repology, every name
// stays as it is, except in the AUR's column.
func (a *app) unknownName(name, column string) string {
	asIs := name
	if column == "aur" {
		asIs = ""
	}
	if !a.settings.Enabled("repology.enabled") {
		return asIs
	}
	r := a.repology()
	main := column
	if main == "aur" {
		main = "arch"
	}
	if main == a.system {
		if a.backend().Has(name) {
			return asIs
		}
		if aur, ok := a.backend().(aurBackend); ok && aur.HasAUR(name) {
			if column == "aur" {
				return name
			}
			return ""
		}
	} else {
		if r.Redirect(a.repologyRepo(main), name) != "" {
			return asIs
		}
		if main == "arch" && r.Redirect("aur", name) != "" {
			if column == "aur" {
				return name
			}
			return ""
		}
	}
	// Repology waits a second between requests: say why, once per name.
	if column != "aur" {
		a.ui.Info("Looking up %s on Repology...", name)
	}
	project := r.Redirect("arch", name)
	archName := ""
	if project != "" {
		// The name is the Arch package: its counterparts, not the project's
		// main package.
		archName = name
	} else if len(r.Project(name)) > 0 {
		project = name
	}
	if project == "" {
		return asIs
	}
	packages := r.Project(project)
	if archName == "" {
		archName = repology.Pick(packages, "arch", project, "")
	}
	switch column {
	case "arch":
		if archName != "" {
			return archName
		}
		if repology.Pick(packages, "aur", project, "") == "" {
			return name
		}
		return ""
	case "aur":
		if archName != "" {
			return ""
		}
		return repology.Pick(packages, "aur", project, "")
	}
	if picked := repology.Pick(packages, a.repologyRepoIn(column, packages), project, archName); picked != "" {
		return picked
	}
	a.ui.Info("Repology has no %s package of %s; trying the name as it is.", column, name)
	return name
}

// repology returns the Repology client, caching in upkg's cache, else,
// where this user cannot write it, in the user's own, so that what apply
// looks up is not asked again on every run.
func (a *app) repology() *repology.Client {
	if a.repologyClient == nil {
		a.repologyClient = repology.New(a.answersCache("repology"))
	}
	return a.repologyClient
}

// answersCache returns the cache to keep a site's answers in, under dir:
// upkg's, else, where this user cannot write it, the user's own; and
// whether it is not upkg's own.
func (a *app) answersCache(dir string) (root string, override bool) {
	root = a.cacheDir()
	_, override = a.settings.Lookup("cache")
	if !cache.Writable(root, filepath.Join(root, dir), override) {
		home := a.env["XDG_CACHE_HOME"]
		if home == "" {
			home = filepath.Join(a.env["HOME"], ".cache")
		}
		if a.env["HOME"] != "" || a.env["XDG_CACHE_HOME"] != "" {
			root, override = filepath.Join(home, "upkg"), true
		}
	}
	return root, override
}

// addRecipeSources fills, on Arch, the source of info's rows that have
// none, as their homepage is not on a forge, from the recipe the package is
// built from: what it downloads.
func (a *app) addRecipeSources(rows [][]string) {
	if a.system != "arch" {
		return
	}
	source, repository := slices.Index(infoFields, "source"), slices.Index(infoFields, "repository")
	var recipes *recipe.Client
	for _, row := range rows {
		if len(row) <= source || row[source] != "" || row[0] == "" || row[repository] == "" || row[repository] == "local" {
			continue
		}
		if recipes == nil {
			recipes = recipe.New(a.answersCache("recipes"))
		}
		if !recipes.Cached(row[repository], row[0]) {
			a.ui.Info("Reading %s's recipe for its source...", row[0])
		}
		row[source] = recipes.Source(row[repository], row[0])
	}
}

// repologyRepo returns Repology's repository of a column.
func (a *app) repologyRepo(column string) string {
	return repology.Repo(column, a.system, a.settings.Get("repology.repo"))
}

// repologyRepoIn returns the repository of a column to pick a project's
// packages from: another system's newest release the project is in, this
// system's own.
func (a *app) repologyRepoIn(column string, packages []repology.Package) string {
	repo := a.repologyRepo(column)
	if column != a.system {
		repo = repology.Newest(packages, repo)
	}
	return repo
}

// systemNames returns the names of packages on this system, and on Arch
// the AUR's too, once each.
func (a *app) systemNames(packages []string) []string {
	names := a.resolve(a.system, packages)
	if a.system == "arch" {
		names = append(names, a.resolve("aur", packages)...)
	}
	var unique []string
	seen := map[string]bool{}
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			unique = append(unique, name)
		}
	}
	return unique
}

// install installs packages by their names here, and on Arch the AUR ones.
// It first prints what it would install, dependencies included, as ls
// prints packages, and asks, unless with -n or -y; then the package manager
// does not ask again, but the AUR helper, which builds, does. Where the
// package manager cannot preview, it asks as it does. A dry run then names
// the packages installed already, which the package manager skips.
func (a *app) install(names, aurNames []string, o pkgmgr.InstallOptions) int {
	b := a.backend()
	installed := map[string]bool{}
	for _, name := range b.Installed() {
		installed[name] = true
	}
	previewed, totals, ok := a.preview(names, aurNames, o, installed)
	proceed, _, code := a.confirm(previewed, totals, ok, "installation", "Nothing to install: installed already.")
	if !proceed {
		return code
	}
	if len(names) > 0 {
		saved := a.runner.Rewrite
		if ok {
			a.runner.Rewrite = pkgmgr.Yes
		}
		err := b.Install(a.runner, names, o)
		a.runner.Rewrite = saved
		if err != nil {
			return a.failure(err)
		}
	}
	if len(aurNames) > 0 {
		if aur, ok := b.(aurBackend); ok {
			if err := aur.InstallAUR(a.runner, aurNames, o); err != nil {
				return a.failure(err)
			}
		}
	}
	if a.runner.DryRun && !o.Reinstall {
		all := append(append([]string{}, names...), aurNames...)
		var already, missing []string
		for _, name := range all {
			if installed[name] {
				already = append(already, name)
			} else {
				missing = append(missing, name)
			}
		}
		if len(already) > 0 {
			a.ui.Info("Installed already, %d of %d: %s", len(already), len(all), strings.Join(already, " "))
			if len(missing) > 0 && !ok {
				a.ui.Info("To install, %d of %d: %s", len(missing), len(all), strings.Join(missing, " "))
			}
		}
	}
	return exitOK
}

// preview returns what an install would add, as ls's table: the package
// manager's preview, the names given explicit unless as dependencies, and
// on Arch the AUR packages not installed yet, unless reinstalling. ok is
// false when the package manager cannot preview.
func (a *app) preview(names, aurNames []string, o pkgmgr.InstallOptions, installed map[string]bool) (t output.Table, s sizes, ok bool) {
	var records pkgmgr.Records
	if len(names) > 0 {
		found, err := a.backend().Preview(names, o)
		if err != nil {
			return output.Table{}, sizes{}, false
		}
		records = found
	}
	if len(aurNames) > 0 {
		if aur, isAUR := a.backend().(aurBackend); isAUR {
			for _, record := range aur.PreviewAUR(aurNames) {
				if o.Reinstall || !installed[record[0]] {
					records = append(records, record)
				}
			}
		}
	}
	targets := map[string]bool{}
	for _, name := range append(append([]string{}, names...), aurNames...) {
		targets[name] = true
	}
	// name, version, repository, size, description to ls's first fields.
	listed := make(pkgmgr.Records, len(records))
	var sized pkgmgr.Records // the rows with a size, whose versions installed count as replaced
	for i, r := range records {
		explicit := "no"
		if targets[r[0]] && !o.AsDeps {
			explicit = "yes"
		}
		listed[i] = []string{r[0], r[1], r[2], sizeBytes(r[3]), explicit, r[4]}
		if s.add(listed[i], at(r, 5)) {
			sized = append(sized, listed[i])
		}
	}
	s.replaced = a.installedSize(sized)
	rows := a.addPopularity(listed, 6, false)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i][4] != rows[j][4] {
			return rows[i][4] == "yes"
		}
		return rows[i][0] < rows[j][0]
	})
	return output.Table{Fields: listFields, Rows: rows}, s, true
}

// sizes are a preview's totals, in bytes: to download, installed by what
// it adds or freed by what it removes, and the installed size of the
// versions it replaces.
type sizes struct {
	download, installed, replaced int64
	unknown                       int // the packages without a size, such as those built here
	dependencies                  int // of the packages, those pulled in, not asked for
	removal                       bool
}

// builds are the repositories of the packages built here, whose sizes are
// known only once built.
var builds = map[string]bool{"aur": true, "xbps-src": true, "ports": true}

// add counts a row of ls's table: its size, and its download size; it
// reports whether the row has a size, as those built here have not, while
// a meta package's empty one is none.
func (s *sizes) add(row []string, download string) bool {
	size := row[3]
	if size == "" && builds[row[2]] {
		s.unknown++
		return false
	}
	n, _ := strconv.ParseInt(size, 10, 64)
	d, _ := strconv.ParseInt(sizeBytes(download), 10, 64)
	s.installed += n
	s.download += d
	return true
}

// summary writes the totals as pacman does: what to download, what is
// installed, and the net change when it replaces versions; or what a
// removal frees. The packages without a size are left out, and counted.
func (s sizes) summary() string {
	size := func(n int64) string { return output.Readable("size", strconv.FormatInt(n, 10)) }
	note := ""
	if s.unknown > 0 {
		note = fmt.Sprintf(" (%d %s without a size, such as those built here)", s.unknown, plural(s.unknown, "package"))
	}
	if s.installed == 0 && s.download == 0 && s.unknown > 0 {
		return fmt.Sprintf("No size known for the %d %s, such as those built here.", s.unknown, plural(s.unknown, "package"))
	}
	if s.removal {
		return "Frees " + size(s.installed) + note + "."
	}
	var parts []string
	if s.download > 0 {
		parts = append(parts, "download "+size(s.download))
	}
	parts = append(parts, "installed "+size(s.installed))
	if s.replaced > 0 {
		net, sign := s.installed-s.replaced, "+"
		if net < 0 {
			net, sign = -net, "-"
		}
		parts = append(parts, "net "+sign+size(net))
	}
	if s.dependencies > 0 {
		noun := "dependencies"
		if s.dependencies == 1 {
			noun = "dependency"
		}
		parts = append(parts, fmt.Sprintf("%d %s pulled in", s.dependencies, noun))
	}
	summary := strings.Join(parts, ", ")
	return strings.ToUpper(summary[:1]) + summary[1:] + note + "."
}

// table is the totals as a details table, as info prints a package's:
// how many packages, what to download, what is installed, and the net
// change; or what a removal frees; and how many have no size.
func (s sizes) table(packages int) output.Table {
	size := func(n int64) string { return output.Readable("size", strconv.FormatInt(n, 10)) }
	fields := []string{"totals", "Packages"}
	row := []string{"Totals", strconv.Itoa(packages)}
	put := func(field, value string) {
		fields = append(fields, field)
		row = append(row, value)
	}
	if s.dependencies > 0 {
		put("Dependencies", fmt.Sprintf("%d, pulled in", s.dependencies))
	}
	switch {
	case s.removal:
		put("Frees", size(s.installed))
	default:
		if s.download > 0 {
			put("Download", size(s.download))
		}
		if s.installed > 0 || s.unknown == 0 {
			put("Installed", size(s.installed))
		}
		if s.replaced > 0 {
			net, sign := s.installed-s.replaced, "+"
			if net < 0 {
				net, sign = -net, "-"
			}
			put("Net Upgrade Size", sign+size(net))
		}
	}
	if s.unknown > 0 {
		put("No Size", fmt.Sprintf("%d, built here", s.unknown))
	}
	return output.Table{Fields: fields, Rows: [][]string{row}}
}

// merge adds another preview's totals.
func (s *sizes) merge(o sizes) {
	s.download += o.download
	s.installed += o.installed
	s.replaced += o.replaced
	s.unknown += o.unknown
	s.dependencies += o.dependencies
}

// plural returns a noun for a count: package, or packages.
func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

// installedSize returns the installed size of the versions installed of
// the rows' packages, as ls gives it.
func (a *app) installedSize(rows pkgmgr.Records) int64 {
	wanted := map[string]bool{}
	for _, row := range rows {
		wanted[row[0]] = true
	}
	records, _ := a.backend().Inventory(nil)
	var total int64
	for _, record := range records {
		if wanted[record[0]] {
			n, _ := strconv.ParseInt(record[3], 10, 64)
			total += n
		}
	}
	return total
}

// confirm prints a preview, what a command would change, and asks before
// the change, unless with -n or -y: proceed tells whether to make it, and
// confirmed whether upkg asked, so that the package manager need not ask
// again; code is the exit code when not. Without a preview, which ok
// tells, the package manager asks as it does.
func (a *app) confirm(t output.Table, s sizes, ok bool, change, nothing string) (proceed, confirmed bool, code int) {
	if !ok {
		return true, false, exitOK
	}
	if len(t.Rows) == 0 {
		a.ui.Info("%s", nothing)
		return false, false, exitOK
	}
	if a.previewSort != "" {
		a.sortBy(t.Rows, a.previewSort)
	}
	columns := a.columnsFor("", "name version repository size explicit rank description")
	if code := a.done(a.render(t, false, columns)); code != exitOK {
		return false, false, code
	}
	// The totals, on stderr, so that stdout stays the rows alone: a table
	// under the table, else a line.
	if a.ui.Format == ui.Human {
		if code := a.done(a.renderTo(a.ui.Err, s.table(len(t.Rows)), true, "")); code != exitOK {
			return false, false, code
		}
	} else {
		a.ui.Info("%s", s.summary())
	}
	if !a.runner.DryRun && !a.opts.yes && !a.ui.Confirm(a.runner.In, "Proceed with "+change+"?") {
		return false, false, exitUsage
	}
	return true, true, exitOK
}

// previewTable makes a preview's records, as Inventory gives them and
// maybe the download size after, ls's table, by name, with its sizes'
// summary: what a removal frees, or what an upgrade downloads and installs,
// and its net change. ok is false without records, when err tells the
// preview failed.
func (a *app) previewTable(records pkgmgr.Records, err error, removal bool) (t output.Table, s sizes, ok bool) {
	if err != nil {
		return output.Table{}, sizes{}, false
	}
	listed := make(pkgmgr.Records, len(records))
	s.removal = removal
	var sized pkgmgr.Records // the rows with a size, whose versions installed count as replaced
	for i, r := range records {
		listed[i] = []string{r[0], r[1], r[2], sizeBytes(r[3]), r[4], r[5]}
		if s.add(listed[i], at(r, 6)) {
			sized = append(sized, listed[i])
		}
	}
	if !removal {
		s.replaced = a.installedSize(sized)
	}
	rows := a.addPopularity(listed, 6, false)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })
	return output.Table{Fields: listFields, Rows: rows}, s, true
}

// installCommand installs packages, and with -f reinstalls them.
func (a *app) installCommand(args []string, o pkgmgr.InstallOptions, t listTarget) int {
	if code, bad := a.badSort(&a.previewSort); bad {
		return code
	}
	if code, bad := a.checkTarget(t); bad {
		return code
	}
	if len(args) == 0 {
		return a.usage("%s needs at least one package.", a.name())
	}
	if code := a.installIDs(args, o); code != exitOK || !t.set() {
		return code
	}
	return a.declare(t, args, o.AsDeps)
}

// remove removes packages and their unneeded dependencies.
// With cascade, it removes the packages that depend on them too; without,
// a failed removal names those, and how to remove them too.
func (a *app) remove(args []string, cascade bool, t listTarget) int {
	if code, bad := a.checkTarget(t); bad {
		return code
	}
	if code := a.removePackages(args, cascade); code != exitOK || !t.set() {
		return code
	}
	return a.undeclare(t, args)
}

// removePackages removes packages and their unneeded dependencies.
func (a *app) removePackages(args []string, cascade bool) int {
	if code, bad := a.badSort(&a.previewSort); bad {
		return code
	}
	if len(args) == 0 {
		return a.usage("%s needs at least one package.", a.name())
	}
	names := a.systemNames(args)
	if len(names) == 0 {
		return exitOK
	}
	b := a.backend()
	records, err := b.PreviewRemove(names, cascade)
	t, totals, ok := a.previewTable(records, err, true)
	proceed, confirmed, code := a.confirm(t, totals, ok, "removal", "Nothing to remove.")
	if !proceed {
		return code
	}
	saved := a.runner.Rewrite
	if confirmed {
		a.runner.Rewrite = pkgmgr.Yes
	}
	err = b.Remove(a.runner, names, cascade)
	a.runner.Rewrite = saved
	if err != nil {
		code := a.failure(err)
		if d, ok := b.(pkgmgr.DependentsBackend); ok && !cascade {
			if dependents := pkgmgr.Cascade(d, names); len(dependents) > 0 {
				a.ui.Error("Installed packages depend on %s: %s. Remove them too with upkg rm %s, or upkg rm -C %s.",
					strings.Join(names, " "), strings.Join(dependents, " "),
					strings.Join(append(append([]string{}, names...), dependents...), " "), strings.Join(names, " "))
			}
		}
		return code
	}
	return exitOK
}

// mark marks installed packages as dependencies, or as explicit.
func (a *app) mark(args []string, asDeps, explicit bool) int {
	if asDeps == explicit {
		return a.usage("%s needs one of -d and -e.", a.name())
	}
	if len(args) == 0 {
		return a.usage("%s needs at least one package.", a.name())
	}
	names := a.systemNames(args)
	if len(names) == 0 {
		return exitOK
	}
	if err := a.backend().Mark(a.runner, names, asDeps); err != nil {
		return a.failure(err)
	}
	return exitOK
}

// upgrade syncs the package lists and upgrades everything.
func (a *app) upgrade(args []string) int {
	o := pkgmgr.UpgradeOptions{Repos: true, Builds: true}
	switch {
	case len(args) > 1:
		return a.usage("%s takes repos, builds, or nothing.", a.name())
	case len(args) == 1 && args[0] == "repos":
		o.Builds = false
	case len(args) == 1 && args[0] == "builds":
		o.Repos = false
	case len(args) == 1:
		return a.usage("%s takes repos, builds, or nothing, not %s.", a.name(), args[0])
	}
	b := a.backend()
	builder, builds := b.(pkgmgr.Builder)
	if !o.Repos && !builds {
		a.ui.Error("upkg cannot build packages on %s yet.", a.system)
		return exitUnsupported
	}
	o.Builds = o.Builds && builds
	if code, bad := a.badSort(&a.previewSort); bad {
		return code
	}
	records, err := b.PreviewUpgrade(a.runner, o)
	t, totals, ok := a.previewTable(records, err, false)
	proceed, confirmed, code := a.confirm(t, totals, ok, "the upgrade", "Nothing to upgrade.")
	if !proceed {
		// The builds may still have new commits, which no preview can know:
		// the builder looks, and asks itself.
		if o.Builds && code == exitOK {
			if err := builder.UpgradeBuilds(a.runner); err != nil {
				return a.failure(err)
			}
		}
		return code
	}
	o.Confirmed = confirmed
	if err := b.Upgrade(a.runner, o); err != nil {
		return a.failure(err)
	}
	return exitOK
}

// searchCommand searches the package lists for terms.
func (a *app) searchCommand(args []string, installedOnly bool, origin, outdated string) int {
	if len(args) == 0 {
		return a.usage("%s needs at least one term.", a.name())
	}
	origins, code, bad := a.origins(origin)
	if bad {
		return code
	}
	states, code, bad := a.outdatedStates(outdated)
	if bad {
		return code
	}
	return a.search(args, installedOnly, origins, states)
}

// outdatedStates are a version's states, as --outdated takes them: none,
// installed and up to date; update, a newer one to install; flagged out of
// date.
var outdatedStates = []string{"none", "update", "flagged"}

// outdatedStates reads --outdated: states separated by commas; nil for
// none.
func (a *app) outdatedStates(value string) (map[string]bool, int, bool) {
	if value == "" {
		return nil, exitOK, false
	}
	states := map[string]bool{}
	for _, state := range strings.Split(value, ",") {
		if !slices.Contains(outdatedStates, state) {
			return nil, a.usage("No such state: %s; the states: %s", state, strings.Join(outdatedStates, ", ")), true
		}
		states[state] = true
	}
	return states, exitOK, false
}

// keepOutdated keeps the rows whose version is in one of states, all of
// them for none: none matches an installed package with nothing to update,
// as a package not installed has no state but flagged.
func keepOutdated(fields []string, rows [][]string, states map[string]bool) [][]string {
	if states == nil {
		return rows
	}
	outdated, installed := slices.Index(fields, "outdated"), slices.Index(fields, "installed")
	kept := rows[:0]
	for _, row := range rows {
		reasons := strings.Split(row[outdated], ",")
		upToDate := row[outdated] == "" && (installed < 0 || row[installed] == "yes")
		if states["none"] && upToDate ||
			states["update"] && slices.Contains(reasons, "update") ||
			states["flagged"] && slices.Contains(reasons, "flagged") {
			kept = append(kept, row)
		}
	}
	return kept
}

// origins reads --origin: origins separated by commas, each official,
// community, or local; nil for none.
func (a *app) origins(value string) (map[string]bool, int, bool) {
	if value == "" {
		return nil, exitOK, false
	}
	origins := map[string]bool{}
	for _, origin := range strings.Split(value, ",") {
		switch origin {
		case pkgmgr.Official, pkgmgr.Community, pkgmgr.Local:
			origins[origin] = true
		default:
			return nil, a.usage("No such origin: %s; the origins: official, community, local", origin), true
		}
	}
	return origins, exitOK, false
}

// keepOrigins keeps the rows whose origin is one of origins, all of them
// for none; a system that tells no package's origin yet is an error, not
// a list of nothing.
func (a *app) keepOrigins(fields []string, rows [][]string, origins map[string]bool) ([][]string, int, bool) {
	if origins == nil {
		return rows, exitOK, false
	}
	a.addDerived(output.Table{Fields: fields, Rows: rows})
	origin := slices.Index(fields, "origin")
	told := false
	kept := rows[:0]
	for _, row := range rows {
		told = told || row[origin] != ""
		if origins[row[origin]] {
			kept = append(kept, row)
		}
	}
	if !told && len(rows) > 0 {
		a.ui.Error("Where packages come from is not told on %s yet.", a.system)
		return nil, exitUnsupported, true
	}
	return kept, exitOK, false
}

// queryCommand runs info and files on packages.
func (a *app) queryCommand(command string, args []string) int {
	if len(args) == 0 {
		return a.usage("%s needs at least one package.", a.name())
	}
	names := a.systemNames(args)
	if len(names) == 0 {
		a.ui.Error("No package named: %s", strings.Join(args, " "))
		return exitUnsupported
	}
	return a.query(command, names)
}

// owner prints the packages that own files or commands.
func (a *app) owner(args []string) int {
	if len(args) == 0 {
		return a.usage("%s needs at least one file or command.", a.name())
	}
	var records pkgmgr.Records
	var failed error
	for _, arg := range args {
		found, err := a.backend().Owner(ownerPath(arg))
		records = append(records, found...)
		if err != nil {
			failed = err
		}
	}
	return a.show(output.Table{Fields: ownerFields, Rows: pad(records, len(ownerFields))}, false, a.opts.columns, failed)
}

// listOptions are ls's: only the packages with an update, or installed
// by name, and the field to sort by.
type listOptions struct {
	upgradable, explicit   bool
	sort, origin, outdated string
}

// list prints the installed packages, or those named, as search prints
// its results: by name, or by a field, numbers the largest first, and in
// human output, as search does, the largest last.
func (a *app) list(args []string, o listOptions) int {
	if code, bad := a.badSort(&o.sort); bad {
		return code
	}
	origins, code, bad := a.origins(o.origin)
	if bad {
		return code
	}
	states, code, bad := a.outdatedStates(o.outdated)
	if bad {
		return code
	}
	var names []string
	if len(args) > 0 {
		if names = a.systemNames(args); len(names) == 0 {
			a.ui.Error("No package named: %s", strings.Join(args, " "))
			return exitUnsupported
		}
	}
	records, err := a.backend().Inventory(names)
	rows := a.addPopularity(records, 6, false)
	a.addUpdates(listFields, rows, false, false)
	outdated, explicit := slices.Index(listFields, "outdated"), slices.Index(listFields, "explicit")
	rows = slices.DeleteFunc(rows, func(row []string) bool {
		return o.upgradable && !slices.Contains(strings.Split(row[outdated], ","), "update") ||
			o.explicit && row[explicit] != "yes"
	})
	if rows, code, bad = a.keepOrigins(listFields, rows, origins); bad {
		return code
	}
	rows = keepOutdated(listFields, rows, states)
	a.sortBy(rows, o.sort)
	columns := a.columnsFor(a.settings.Get("columns.ls"), lsColumns)
	return a.show(output.Table{Fields: listFields, Rows: rows}, false, columns, err)
}

// badSort reports a field to sort by that ls's table has not, with the
// usage error's exit code; "" is none. A field may be given by the start
// of its name, when no other starts so, such as repo for repository; it is
// then written in full. A - before it, as in -size, reverses the order.
func (a *app) badSort(field *string) (code int, bad bool) {
	reverse, name := "", *field
	if rest, ok := strings.CutPrefix(name, "-"); ok {
		reverse, name = "-", rest
	}
	if *field == "" || slices.Contains(listFields, name) {
		return exitOK, false
	}
	var matches []string
	for _, f := range listFields {
		if name != "" && strings.HasPrefix(f, name) {
			matches = append(matches, f)
		}
	}
	switch len(matches) {
	case 1:
		*field = reverse + matches[0]
		return exitOK, false
	case 0:
		return a.usage("No such field to sort by: %s; the fields: %s", name, strings.Join(listFields, ", ")), true
	}
	return a.usage("%s could be %s.", name, strings.Join(matches, " or ")), true
}

// sortBy sorts rows of ls's table by a field, as sortRows does; in human
// output, as search does, numbers the largest last, just above the prompt.
// A - before the field reverses the order.
func (a *app) sortBy(rows [][]string, field string) {
	a.addDerived(output.Table{Fields: listFields, Rows: rows})
	field, reverse := strings.CutPrefix(field, "-")
	key := slices.Index(listFields, field)
	numeric := sortRows(rows, key, reverse)
	if numeric && a.ui.Format == ui.Human && a.ui.SearchOrder == "last" {
		// Reversed, the largest first, as in text; else last.
		if reverse {
			sortRows(rows, key, false)
		} else {
			slices.Reverse(rows)
		}
		// The most relevant, for the links' lookups: the largest numbers.
		a.relevantLast = !reverse
	}
}

// sortRows sorts rows by a field: as numbers, the largest first and the
// empty last, when every value is a number or empty, such as size or a
// share like 79.79%, and reports so; else as text. Ties go by name.
// Reversed, the order is, but for the empty numbers, still last.
func sortRows(rows [][]string, key int, reverse bool) (numeric bool) {
	number := func(value string) (float64, bool) {
		n, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
		return n, err == nil
	}
	numeric = key > 0
	for _, row := range rows {
		if _, ok := number(row[key]); !ok && row[key] != "" {
			numeric = false
			break
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if numeric {
			ni, oki := number(rows[i][key])
			nj, okj := number(rows[j][key])
			if oki != okj {
				return oki
			}
			if ni != nj {
				return ni > nj != reverse
			}
		} else if rows[i][key] != rows[j][key] {
			return rows[i][key] < rows[j][key] != reverse
		}
		return rows[i][0] < rows[j][0] != reverse
	})
	return numeric
}

// autoremove removes dependencies nothing needs any more.
func (a *app) autoremove(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	if code, bad := a.badSort(&a.previewSort); bad {
		return code
	}
	b := a.backend()
	records, err := b.PreviewPrune()
	t, totals, ok := a.previewTable(records, err, true)
	proceed, confirmed, code := a.confirm(t, totals, ok, "removal", "Nothing to prune.")
	if !proceed {
		return code
	}
	saved := a.runner.Rewrite
	if confirmed {
		a.runner.Rewrite = pkgmgr.Yes
	}
	err = b.Autoremove(a.runner)
	a.runner.Rewrite = saved
	if err != nil {
		return a.failure(err)
	}
	return exitOK
}

// ownerPath returns a file's path, or a command's when the argument has no
// slash.
func ownerPath(arg string) string {
	if strings.Contains(arg, "/") {
		return arg
	}
	if path, err := exec.LookPath(arg); err == nil {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	return arg
}

// pad fills each record up to n fields, as a system without the last ones
// leaves them out.
func pad(records pkgmgr.Records, n int) [][]string {
	rows := make([][]string, len(records))
	for i, record := range records {
		row := make([]string, n)
		copy(row, record)
		rows[i] = row
	}
	return rows
}

// show renders a query's records, then returns the query's exit code.
func (a *app) show(t output.Table, details bool, columns string, queryErr error) int {
	if len(t.Rows) > 0 {
		if code := a.done(a.render(t, details, columns)); code != exitOK {
			return code
		}
	} else if a.ui.Format == ui.JSON {
		a.render(t, details, columns)
	}
	if queryErr != nil {
		return a.failure(queryErr)
	}
	return exitOK
}

// infoColumns returns info's fields, in their order: -c's, else, in human
// output, columns.info's, else infoColumns; after the name, which titles
// each package, wherever the list has it.
func (a *app) infoColumns() string {
	columns := a.columnsFor(a.settings.Get("columns.info"), infoColumns)
	if columns == "" {
		return ""
	}
	var rest []string
	for _, field := range strings.FieldsFunc(columns, func(r rune) bool { return r == ',' || r == ' ' }) {
		if field != "name" {
			rest = append(rest, field)
		}
	}
	return strings.Join(append([]string{"name"}, rest...), ",")
}

// query runs info, files, or versions.
func (a *app) query(command string, names []string) int {
	b := a.backend()
	if command == "info" {
		records, err := b.Info(names)
		rows := a.addPopularity(records, 8, true)
		a.addInstalledSizes(infoFields, rows)
		a.addRecipeSources(rows)
		a.addUpdates(infoFields, rows, false, true)
		return a.show(output.Table{Fields: infoFields, Rows: rows}, true, a.infoColumns(), err)
	}
	records, err := b.Files(names)
	return a.show(output.Table{Fields: filesFields, Rows: pad(records, 2)}, false, a.opts.columns, err)
}

// search prints the packages matching a term: the one named first, then
// the system's, then the AUR's, each highest ranked first; in human output
// the most relevant last, above the prompt, unless UPKG_SEARCH_ORDER is
// first. A regular expression keeps the package manager's order.
func (a *app) search(terms []string, installedOnly bool, origins, states map[string]bool) int {
	term := terms[0]
	records, err := a.backend().Search(term)
	rows := a.addPopularity(records, 5, false)
	a.addUpdates(searchFields, rows, true, true)
	a.addSizes(rows)
	a.addInstalledSizes(searchFields, rows)
	// The package manager has the first term; the rows have the others too.
	var kept [][]string
	for _, row := range rows {
		if (!installedOnly || row[3] == "yes") && hasTerms(row[0]+" "+row[4], terms[1:]) {
			kept = append(kept, row)
		}
	}
	rows = kept
	rows, code, bad := a.keepOrigins(searchFields, rows, origins)
	if bad {
		return code
	}
	rows = keepOutdated(searchFields, rows, states)
	if len(terms) > 1 {
		term = "" // no package is named after several terms
	}
	if plainTerm.MatchString(terms[0]) {
		group := func(row []string) int {
			switch {
			case row[0] == term:
				return 0
			case row[2] == "aur":
				return 2
			}
			return 1
		}
		rank := func(row []string) float64 {
			if r, err := strconv.ParseFloat(row[10], 64); err == nil {
				return r
			}
			return -1
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if gi, gj := group(rows[i]), group(rows[j]); gi != gj {
				return gi < gj
			}
			if ri, rj := rank(rows[i]), rank(rows[j]); ri != rj {
				return ri > rj
			}
			if rows[i][0] != rows[j][0] {
				return rows[i][0] < rows[j][0]
			}
			return strings.Join(rows[i], "\t") < strings.Join(rows[j], "\t")
		})
		if a.ui.Format == ui.Human && a.ui.SearchOrder == "last" {
			a.relevantLast = true
			for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	columns := a.columnsFor(a.settings.Get("columns.find"), searchColumns)
	return a.show(output.Table{Fields: searchFields, Rows: rows}, false, columns, err)
}

// addSizes adds the installed size to search's rows, from the index while
// it is current: the line of the row's repository, else the package
// manager's first; the AUR's have none.
func (a *app) addSizes(rows [][]string) {
	x := index.Open(a.cacheDir())
	for i, row := range rows {
		size := ""
		if x.Current() && row[2] != "aur" {
			lines := x.Rows(row[0])
			for _, line := range lines {
				if line[index.Repository] == row[2] {
					size = line[index.Size]
					break
				}
			}
			if size == "" {
				for _, line := range lines {
					if line[index.Version] != "" && line[index.Repository] != "aur" {
						size = line[index.Size]
						break
					}
				}
			}
		}
		rows[i] = append(row, size)
	}
}

// addInstalledSizes fills, in fields' size, the size of the rows' packages
// that have none, as the AUR's do not, from the package manager's own
// record of them where they are installed.
func (a *app) addInstalledSizes(fields []string, rows [][]string) {
	fillSizes(fields, rows, func(names []string) pkgmgr.Records {
		records, _ := a.backend().Inventory(names)
		return records
	})
}

// fillSizes fills the sizes rows lack from their packages' installed
// records, as inventory gives them, by name: name, version, repository,
// size; installed, when fields has it, says which packages are.
func fillSizes(fields []string, rows [][]string, inventory func([]string) pkgmgr.Records) {
	size, installed := slices.Index(fields, "size"), slices.Index(fields, "installed")
	lacking := func(row []string) bool {
		return len(row) > size && row[size] == "" && (installed < 0 || row[installed] == "yes")
	}
	var names []string
	for _, row := range rows {
		if lacking(row) {
			names = append(names, row[0])
		}
	}
	if len(names) == 0 {
		return
	}
	sizes := map[string]string{}
	for _, record := range inventory(names) {
		if len(record) > 3 {
			sizes[record[0]] = record[3]
		}
	}
	for _, row := range rows {
		if lacking(row) {
			row[size] = sizes[row[0]]
		}
	}
}

// hasTerms reports whether text has every term, ignoring case.
func hasTerms(text string, terms []string) bool {
	text = strings.ToLower(text)
	for _, term := range terms {
		if !strings.Contains(text, strings.ToLower(term)) {
			return false
		}
	}
	return true
}

// plainTerm matches a search term that names a package, not a regular
// expression.
var plainTerm = regexp.MustCompile(`^[A-Za-z0-9@._+-]{2,}$`)

// index returns the popularity index, which catalog sync keeps: each
// package's fields after its name.
// The popularity index's fields after the name, as catalog sync writes
// them.
const (
	indexArch       = iota // arch_installs
	indexDebian            // debian_installs
	indexVotes             // aur_votes
	indexPopularity        // aur_popularity
	indexRank              // rank
	indexOutdated          // outdated: flagged
	indexHome              // the homepage
	indexSource            // the source repository
	indexPage              // the package's page
)

// at returns a record's field i, or "" when it has fewer.
func at(record []string, i int) string {
	if i < len(record) {
		return record[i]
	}
	return ""
}

// recordNames returns the records' first fields: their package names.
func recordNames(records pkgmgr.Records) []string {
	names := make([]string, len(records))
	for i, record := range records {
		names[i] = record[0]
	}
	return names
}

// index returns the package index's popularity fields of names, after
// the name: arch_installs, debian_installs, aur_votes, aur_popularity,
// stars, rank, outdated, homepage, source, and page; a name not in it has
// none. They hold while the
// package manager's fields are stale, as after pacman -Sy alone.
func (a *app) index(names []string) map[string][]string {
	if a.popularity == nil {
		a.popularity = map[string][]string{}
		a.indexed = map[string]bool{}
	}
	x := index.Open(a.cacheDir())
	for _, name := range names {
		if a.indexed[name] {
			continue
		}
		a.indexed[name] = true
		if rows := x.Rows(name); len(rows) > 0 {
			a.popularity[name] = rows[0][index.ArchInstalls:]
		}
	}
	return a.popularity
}

// addPopularity pads records to their fields and adds the popularity
// fields, from the index; an AUR record's own votes and popularity win.
// With withSource, the source repository goes first.
func (a *app) addPopularity(records pkgmgr.Records, fields int, withSource bool) [][]string {
	index := a.index(recordNames(records))
	var rows [][]string
	for _, record := range records {
		f := index[record[0]]
		votes := at(record, fields+2)
		if votes == "" {
			votes = at(f, indexVotes)
		}
		pop := at(record, fields+3)
		if pop == "" {
			pop = at(f, indexPopularity)
		}
		rank := at(f, indexRank)
		outdated := at(f, indexOutdated)
		if at(record, fields+4) != "" && !strings.Contains(outdated, "flagged") {
			if outdated == "" {
				outdated = "flagged"
			} else {
				outdated = "flagged," + outdated
			}
		}
		row := make([]string, 0, fields+12)
		for i := 0; i < fields; i++ {
			row = append(row, at(record, i))
		}
		if withSource {
			row = append(row, at(f, indexSource))
		}
		row = append(row, at(f, indexArch), at(f, indexDebian), votes, pop, rank, outdated)
		rows = append(rows, row)
	}
	return rows
}

// addUpdates adds "update" to the outdated field of rows whose package has
// a newer version to install; with onlyInstalled, only for installed rows.
// With latest, the rows' versions are the newest, as search's and info's
// are: where the backend can, only the installed versions are asked for.
func (a *app) addUpdates(fields []string, rows [][]string, onlyInstalled, latest bool) {
	if len(rows) == 0 {
		return
	}
	outdated, installed := -1, -1
	for i, name := range fields {
		switch name {
		case "outdated":
			outdated = i
		case "installed":
			installed = i
		}
	}
	if outdated < 0 {
		return
	}
	// Only the rows' packages, where the backend can ask about some.
	var checked [][]string
	for _, row := range rows {
		if !onlyInstalled || installed < 0 || row[installed] == "yes" {
			checked = append(checked, row)
		}
	}
	var found []string
	if b, ok := a.backend().(interface {
		NewerThanInstalled(map[string]string) []string
	}); ok && latest {
		// A package's first row gives its version, as in the shell version.
		newest := map[string]string{}
		for _, row := range checked {
			if _, seen := newest[row[0]]; !seen {
				newest[row[0]] = row[1]
			}
		}
		found = b.NewerThanInstalled(newest)
	} else if b, ok := a.backend().(interface{ UpgradableOf([]string) []string }); ok {
		names := []string{}
		for _, row := range checked {
			names = append(names, row[0])
		}
		found = b.UpgradableOf(names)
	} else {
		found = a.backend().Upgradable()
	}
	upgradable := map[string]bool{}
	for _, name := range found {
		upgradable[name] = true
	}
	for _, row := range rows {
		if !upgradable[row[0]] || (onlyInstalled && installed >= 0 && row[installed] != "yes") {
			continue
		}
		if row[outdated] == "" {
			row[outdated] = "update"
		} else {
			row[outdated] += ",update"
		}
	}
}

// names prints the installable packages' names, or with -i the installed
// ones, all or those starting with a prefix.
func (a *app) names(args []string, installed bool) int {
	if len(args) > 1 {
		return a.usage("%s takes at most one prefix.", a.name())
	}
	prefix := ""
	if len(args) == 1 {
		prefix = args[0]
	}
	all := a.availableWith(prefix)
	if installed {
		all = a.backend().Installed()
	}
	t := output.Table{Fields: []string{"name"}}
	for _, name := range all {
		if strings.HasPrefix(name, prefix) {
			t.Rows = append(t.Rows, []string{name})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// availableWith returns the installable names that start with a prefix:
// from the backend, where it can pick them quicker than from all of them.
func (a *app) availableWith(prefix string) []string {
	if b, ok := a.backend().(interface{ AvailableWith(string) []string }); ok {
		return b.AvailableWith(prefix)
	}
	return a.backend().Available()
}

// clean removes downloaded packages from the package cache.
func (a *app) clean(args []string, p pkgmgr.CleanOptions) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	if p.Keep != "" && !regexp.MustCompile(`^([0-9]|[1-9][0-9])$`).MatchString(p.Keep) {
		return a.usage("Option -k needs a number of versions: %s", p.Keep)
	}
	if a.system != "arch" && (p.Keep != "" || p.Uninstalled) {
		return a.usage("Options -k and -r work on Arch only.")
	}
	if err := a.backend().Clean(a.runner, p); err != nil {
		return a.failure(err)
	}
	return exitOK
}

// installIDs installs packages, catalog ids or this system's
// names: on Arch, from the AUR those it names.
func (a *app) installIDs(ids []string, o pkgmgr.InstallOptions) int {
	names := a.resolve(a.system, ids)
	var aurNames []string
	if a.system == "arch" {
		aurNames = a.resolve("aur", ids)
	}
	return a.install(names, aurNames, o)
}

// ls's and find's human columns, unless set.
const (
	lsColumns = "name,version,origin,size,rank,worth,description"
	// info's: what the package is first, then where it comes from, then how
	// popular it is; the name titles each.
	infoColumns = "description,url,source,size,origin,repository,version,outdated,depends,license,rank," +
		"worth,arch_installs,debian_installs,aur_popularity,aur_votes"
	searchColumns = "name,version,installed,origin,size,rank,worth,description"
)
