package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
)

// The query commands' fields, the same on every system.
var (
	popularityFields = []string{"arch_installs", "debian_installs", "aur_votes",
		"aur_popularity", "stars", "rank", "rank_per_loc", "outdated"}
	searchFields = append([]string{"name", "version", "repository", "installed",
		"description"}, popularityFields...)
	infoFields = append([]string{"name", "version", "repository", "size",
		"license", "url", "depends", "description", "source", "language", "loc",
		"category"}, popularityFields...)
	versionFields = []string{"name", "version", "outdated"}
	filesFields   = []string{"package", "path"}
	ownerFields   = []string{"path", "package", "version"}
)

// aurBackend is a backend that installs from, and knows, the AUR.
type aurBackend interface {
	InstallAUR(r *system.Runner, names []string, reinstall bool) error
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
	return a.fail(err)
}

// catalogTable returns the catalog, loaded once; nil when there is none.
func (a *app) catalogTable() *output.Table {
	if !a.catalogLoaded {
		a.catalogLoaded = true
		if t, err := a.locations().Load(); err == nil {
			a.cat = &t
		}
	}
	return a.cat
}

// resolve returns the names of packages in a column, such as arch or aur:
// a catalog id's names there, else the system's own package or the AUR's
// of that name; it warns of ids without a name there.
func (a *app) resolve(column string, packages []string) []string {
	cat := a.catalogTable()
	if cat == nil {
		cat = &output.Table{}
	}
	resolved, missing := catalog.Names(*cat, column, packages)
	var names []string
	for _, name := range resolved {
		if name.Unknown == "" {
			names = append(names, strings.Join(name.Names, " "))
			continue
		}
		if n := a.unknownName(name.Unknown, column); n != "" {
			names = append(names, n)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "upkg: no %s package for: %s\n", column, strings.Join(missing, " "))
	}
	// A catalog cell can name several packages.
	var words []string
	for _, n := range names {
		words = append(words, strings.Fields(n)...)
	}
	return words
}

// unknownName returns the name a package that is not a catalog id has in a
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
	if a.settings.Get("UPKG_REPOLOGY") == "off" {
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
	if picked := repology.Pick(packages, a.repologyRepo(column), project, archName); picked != "" {
		return picked
	}
	a.ui.Info("Repology has no %s package of %s; trying the name as it is.", column, name)
	return name
}

// repology returns the Repology client, caching in upkg's cache.
func (a *app) repology() *repology.Client {
	if a.repologyClient == nil {
		_, override := a.settings.Lookup("UPKG_CACHE")
		a.repologyClient = repology.New(a.cacheDir(), override)
	}
	return a.repologyClient
}

// repologyRepo returns Repology's repository of a column.
func (a *app) repologyRepo(column string) string {
	return repology.Repo(column, a.system, a.settings.Get("UPKG_REPOLOGY_REPO"),
		a.settings.Or("UPKG_DEBIAN_REPOLOGY", "debian_13"),
		a.settings.Or("UPKG_FEDORA_REPOLOGY", "fedora_45"))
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
func (a *app) install(names, aurNames []string, reinstall bool) int {
	if len(names) > 0 {
		if err := a.backend().Install(a.runner, names, reinstall); err != nil {
			return a.failure(err)
		}
	}
	if len(aurNames) > 0 {
		if aur, ok := a.backend().(aurBackend); ok {
			if err := aur.InstallAUR(a.runner, aurNames, reinstall); err != nil {
				return a.failure(err)
			}
		}
	}
	return exitOK
}

// runPackages runs install, remove, upgrade, search, info, files, owner,
// versions, names, prune, and autoremove.
func (a *app) runPackages(command string, args []string) int {
	switch command {
	case "install":
		reinstall := false
		rest, code, ok := a.flags(args, "f", func(flag byte, _ string) { reinstall = true })
		if !ok {
			return code
		}
		if len(rest) == 0 {
			a.ui.Error("install needs at least one package.")
			return exitUsage
		}
		names := a.resolve(a.system, rest)
		var aurNames []string
		if a.system == "arch" {
			aurNames = a.resolve("aur", rest)
		}
		return a.install(names, aurNames, reinstall)
	case "remove":
		if len(args) == 0 {
			a.ui.Error("remove needs at least one package.")
			return exitUsage
		}
		names := a.systemNames(args)
		if len(names) == 0 {
			return exitOK
		}
		if err := a.backend().Remove(a.runner, names); err != nil {
			return a.failure(err)
		}
		return exitOK
	case "upgrade":
		if err := a.backend().Upgrade(a.runner); err != nil {
			return a.failure(err)
		}
		return exitOK
	case "search":
		installedOnly := false
		rest, code, ok := a.flags(args, "i", func(byte, string) { installedOnly = true })
		if !ok {
			return code
		}
		if len(rest) != 1 {
			a.ui.Error("search needs one term.")
			return exitUsage
		}
		return a.search(rest[0], installedOnly)
	case "info", "files", "versions":
		if len(args) == 0 {
			a.ui.Error("%s needs at least one package.", command)
			return exitUsage
		}
		names := a.systemNames(args)
		if len(names) == 0 {
			a.ui.Error("No package named: %s", strings.Join(args, " "))
			return exitUnsupported
		}
		return a.query(command, names)
	case "owner":
		if len(args) != 1 {
			a.ui.Error("owner needs one file or command.")
			return exitUsage
		}
		records, err := a.backend().Owner(ownerPath(args[0]))
		return a.show(output.Table{Fields: ownerFields, Rows: pad(records, len(ownerFields))}, false, a.opts.columns, err)
	case "names":
		return a.names(args)
	case "prune":
		return a.prune(args)
	case "autoremove":
		if len(args) > 0 {
			a.ui.Error("autoremove takes no arguments.")
			return exitUsage
		}
		if err := a.backend().Autoremove(a.runner); err != nil {
			return a.failure(err)
		}
		return exitOK
	}
	return exitUnsupported
}

// flags reads a command's own options, getopts style; for each it calls
// set with the flag and its value, for flags listed with a colon after.
func (a *app) flags(args []string, spec string, set func(flag byte, value string)) ([]string, int, bool) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			break
		}
		for i := 1; i < len(arg); i++ {
			at := strings.IndexByte(spec, arg[i])
			if at < 0 || arg[i] == ':' {
				a.ui.Error("Unknown option: -%c", arg[i])
				return nil, exitUsage, false
			}
			if at+1 < len(spec) && spec[at+1] == ':' {
				value := arg[i+1:]
				if value == "" {
					if len(args) == 0 {
						a.ui.Error("Option -%c needs a value.", arg[i])
						return nil, exitUsage, false
					}
					value, args = args[0], args[1:]
				}
				set(arg[i], value)
				break
			}
			set(arg[i], "")
		}
	}
	return args, 0, true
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

// query runs info, files, or versions.
func (a *app) query(command string, names []string) int {
	b := a.backend()
	switch command {
	case "info":
		records, err := b.Info(names)
		rows := a.addPopularity(records, 8, true)
		a.addUpdates(infoFields, rows, false, true)
		return a.show(output.Table{Fields: infoFields, Rows: rows}, true, a.opts.columns, err)
	case "files":
		records, err := b.Files(names)
		return a.show(output.Table{Fields: filesFields, Rows: pad(records, 2)}, false, a.opts.columns, err)
	}
	records, err := b.Version(names)
	index := a.index(recordNames(records))
	rows := make([][]string, len(records))
	for i, record := range records {
		// The index's fields after the name: arch_installs, debian_installs,
		// aur_votes, aur_popularity, stars, rank, outdated, then links.
		reason := at(index[record[0]], indexOutdated)
		rows[i] = []string{record[0], record[1], reason}
	}
	a.addUpdates(versionFields, rows, false, false)
	return a.show(output.Table{Fields: versionFields, Rows: rows}, false, a.opts.columns, err)
}

// search prints the packages matching a term: the one named first, then
// the system's, then the AUR's, each highest ranked first; in human output
// the most relevant last, above the prompt, unless UPKG_SEARCH_ORDER is
// first. A regular expression keeps the package manager's order.
func (a *app) search(term string, installedOnly bool) int {
	records, err := a.backend().Search(term)
	rows := a.addPopularity(records, 5, false)
	a.addUpdates(searchFields, rows, true, true)
	if installedOnly {
		var kept [][]string
		for _, row := range rows {
			if row[3] == "yes" {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if plainTerm.MatchString(term) {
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
	columns := a.columnsFor(a.settings.Get("UPKG_SEARCH_COLUMNS"),
		"name version installed repository rank rank_per_loc description")
	return a.show(output.Table{Fields: searchFields, Rows: rows}, false, columns, err)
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
	indexStars             // stars
	indexRank              // rank
	indexOutdated          // outdated: flagged, upstream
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

// index returns the popularity index's fields of names, after the name:
// arch_installs, debian_installs, aur_votes, aur_popularity, stars, rank,
// outdated, homepage, source, and page.
func (a *app) index(names []string) map[string][]string {
	if a.popularity == nil {
		a.popularity = map[string][]string{}
		a.indexed = map[string]bool{}
	}
	// Only the lines of names not looked for yet are split: the index has
	// every package of the system, and most commands need a few.
	wanted := map[string]bool{}
	for _, name := range names {
		if !a.indexed[name] {
			wanted[name] = true
			a.indexed[name] = true
		}
	}
	if len(wanted) == 0 {
		return a.popularity
	}
	cache := a.cacheDir()
	data, err := os.ReadFile(filepath.Join(cache, "popularity", "index.tsv"))
	if err != nil {
		return a.popularity
	}
	for len(data) > 0 {
		line := data
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			line, data = data[:end], data[end+1:]
		} else {
			data = nil
		}
		tab := bytes.IndexByte(line, '\t')
		if tab < 0 || !wanted[string(line[:tab])] {
			continue
		}
		f := strings.Split(string(line), "\t")
		a.popularity[f[0]] = f[1:]
	}
	return a.popularity
}

// addPopularity pads records to their fields and adds the popularity
// fields: from the index, else from the catalog alone; an AUR record's own
// votes and popularity win. With withCatalog, the catalog's source,
// language, loc, and category go first.
func (a *app) addPopularity(records pkgmgr.Records, fields int, withCatalog bool) [][]string {
	type entry struct{ repo, language, loc, category, stars, rank string }
	known := map[string]entry{}
	if cat := a.catalogTable(); cat != nil {
		for _, row := range cat.Rows {
			e := entry{cat.Get(row, "repo"), cat.Get(row, "language"), cat.Get(row, "loc"),
				cat.Get(row, "category"), cat.Get(row, "stars"), cat.Get(row, "rank")}
			for _, name := range strings.Fields(cat.Get(row, a.system)) {
				if _, seen := known[name]; !seen {
					known[name] = e
				}
			}
		}
	}
	index := a.index(recordNames(records))
	var rows [][]string
	for _, record := range records {
		name := record[0]
		f := index[name]
		e, inCatalog := known[name]
		votes := at(record, fields+2)
		if votes == "" {
			votes = at(f, indexVotes)
		}
		pop := at(record, fields+3)
		if pop == "" {
			pop = at(f, indexPopularity)
		}
		stars := e.stars
		if stars == "" {
			stars = at(f, indexStars)
		}
		rank := at(f, indexRank)
		if rank == "" {
			rank = e.rank
		}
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
		if withCatalog {
			if inCatalog {
				row = append(row, e.repo, e.language, e.loc, e.category)
			} else {
				row = append(row, "", "", "", "")
			}
		}
		row = append(row, at(f, indexArch), at(f, indexDebian), votes, pop, stars, rank,
			rankPerLoc(rank, e.loc), outdated)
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
func (a *app) names(args []string) int {
	installed := false
	if len(args) > 0 && args[0] == "-i" {
		installed, args = true, args[1:]
	}
	if len(args) > 1 {
		a.ui.Error("names takes at most one prefix.")
		return exitUsage
	}
	prefix := ""
	if len(args) == 1 {
		prefix = args[0]
	}
	var all []string
	if installed {
		all = a.backend().Installed()
	} else {
		all = a.backend().Available()
	}
	t := output.Table{Fields: []string{"name"}}
	for _, name := range all {
		if strings.HasPrefix(name, prefix) {
			t.Rows = append(t.Rows, []string{name})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// prune removes downloaded packages.
func (a *app) prune(args []string) int {
	var p pkgmgr.PruneOptions
	rest, code, ok := a.flags(args, "ak:u", func(flag byte, value string) {
		switch flag {
		case 'a':
			p.All = true
		case 'k':
			p.Keep = value
		case 'u':
			p.Uninstalled = true
		}
	})
	if !ok {
		return code
	}
	if len(rest) > 0 {
		a.ui.Error("prune takes no arguments.")
		return exitUsage
	}
	if p.Keep != "" && !regexp.MustCompile(`^([0-9]|[1-9][0-9])$`).MatchString(p.Keep) {
		a.ui.Error("-k needs a number of versions: %s", p.Keep)
		return exitUsage
	}
	if a.system != "arch" && (p.Keep != "" || p.Uninstalled) {
		a.ui.Error("-k and -u work on Arch only.")
		return exitUsage
	}
	if err := a.backend().Prune(a.runner, p); err != nil {
		return a.failure(err)
	}
	return exitOK
}

// groupInstall installs the packages of groups.
func (a *app) groupInstall(ids []string) int {
	names := a.resolve(a.system, ids)
	var aurNames []string
	if a.system == "arch" {
		aurNames = a.resolve("aur", ids)
	}
	return a.install(names, aurNames, false)
}
