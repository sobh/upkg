package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sobh/upkg/internal/lists"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmap"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/ui"
)

// exitPartial is apply's exit code when it converged all it could, but
// some declared names did not resolve.
const exitPartial = 3

// applyOptions are apply's options.
type applyOptions struct {
	prune   bool // remove what is installed explicitly but not declared
	strict  bool // change nothing when a declared name does not resolve
	refresh bool // re-resolve packages.map's lines from their projects
	adopt   bool // declare the drift in the file of lists target names
	target  listTarget
}

// listsDir returns the directory of the host files, the lists, and
// packages.map: UPKG_LISTS, else upkg's config directory.
func (a *app) listsDir() string {
	if dir := a.settings.Get("lists"); dir != "" {
		return dir
	}
	return filepath.Join(a.configDir(), "upkg")
}

// hostName returns this host's name in the lists: UPKG_HOST, else the
// system's host name without its domain.
func (a *app) hostName() string {
	if host := a.settings.Get("host"); host != "" {
		return host
	}
	return systemHostName()
}

// systemHostName returns the system's host name without its domain.
func systemHostName() string {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	return host
}

// problem is a declared name that does not resolve here.
type problem struct {
	item       lists.Item
	kind       string // absent, ambiguous, or unknown
	candidates []string
}

// applyPlan is what apply would change.
type applyPlan struct {
	host            string
	declared        int
	names, aurNames []string          // this system's declared packages
	deps            map[string]bool   // those to have as dependencies, declared with ~
	ids             map[string]string // each package's packages.map id
	problems        []problem
	added           []*pkgmap.Entry // lines new to packages.map
	changed         bool            // whether packages.map changed
}

// apply makes this host's packages what its lists declare: it installs
// what is missing, marks declared dependencies explicit, and reports what
// is installed explicitly but not declared, or with prune removes it. It
// shows the plan and asks once; a second run changes nothing.
func (a *app) apply(args []string, o applyOptions) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments: it applies this host's lists.", a.name())
	}
	if code, bad := a.badSort(&a.previewSort); bad {
		return code
	}
	if code, bad := a.checkTarget(o.target); bad {
		return code
	}
	if o.adopt != (o.target.host || o.target.list != "") || o.target.forget {
		return a.usage("--adopt takes -H, this host's file, or -l LIST, where to declare the drift.")
	}
	dir := a.listsDir()
	host := a.hostName()
	file, err := lists.HostFile(dir, host)
	if err != nil {
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	items, err := lists.Declared(dir, file)
	if err != nil {
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	mapFile := filepath.Join(dir, "packages.map")
	m, err := pkgmap.Read(mapFile)
	if err != nil {
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	if o.refresh {
		a.refreshMap(m)
	}
	plan := a.resolveItems(m, items)
	plan.host, plan.declared = host, len(items)
	plan.changed = plan.changed || o.refresh
	for _, p := range plan.problems {
		if p.kind != "absent" && o.strict {
			a.reportProblems(plan.problems)
			a.ui.Error("Nothing changed: --strict, and some names do not resolve.")
			return exitPartial
		}
	}
	return a.converge(plan, m, mapFile, o)
}

// converge shows the plan, asks, and carries it out.
func (a *app) converge(plan applyPlan, m *pkgmap.Map, mapFile string, o applyOptions) int {
	b := a.backend()
	records, err := b.Inventory(nil)
	if err != nil {
		return a.failure(err)
	}
	explicit := map[string]string{}
	inventory := map[string][]string{}
	for _, r := range records {
		explicit[r[0]] = at(r, 4)
		inventory[r[0]] = r
	}
	// What to do with each declared package: install it, as wanted or as
	// a dependency, or change how it is installed.
	declared := map[string]bool{}
	var install, aurInstall, installDep, aurInstallDep, mark, markDep []string
	sortOut := func(names []string, aur bool) {
		for _, name := range names {
			declared[name] = true
			asDep := plan.deps[name]
			state, installed := explicit[name]
			switch {
			case !installed && !asDep && aur:
				aurInstall = append(aurInstall, name)
			case !installed && !asDep:
				install = append(install, name)
			case !installed && aur:
				aurInstallDep = append(aurInstallDep, name)
			case !installed:
				installDep = append(installDep, name)
			case state == "no" && !asDep:
				mark = append(mark, name)
			case state == "yes" && asDep:
				markDep = append(markDep, name)
			}
		}
	}
	sortOut(plan.names, false)
	sortOut(plan.aurNames, true)
	var drift []string
	for _, r := range records {
		if at(r, 4) == "yes" && !declared[r[0]] {
			drift = append(drift, r[0])
		}
	}
	sort.Strings(drift)
	if o.adopt {
		if len(drift) == 0 {
			a.ui.Info("No drift: every package installed by name is declared.")
			return exitOK
		}
		// Their packages.map lines, from what is installed: no lookups.
		for _, name := range drift {
			if a.findLine(m, name) != nil {
				continue
			}
			e := &pkgmap.Entry{ID: name, Systems: map[string]pkgmap.Value{a.system: {Names: []string{name}}}}
			if at(inventory[name], 2) == "aur" {
				// Not in Arch's repositories: the AUR's.
				e.Systems = map[string]pkgmap.Value{"arch": {Absent: true}, "aur": {Names: []string{name}}}
			}
			m.Add(e)
			plan.added = append(plan.added, e)
			plan.changed = true
		}
		if code := a.saveMap(plan, m, mapFile); code != exitOK {
			return code
		}
		return a.declare(o.target, drift, false)
	}

	// The plan: ls's table with what apply does to each declared package
	// first; what installing them pulls in only counts in the totals.
	t := output.Table{Fields: append([]string{"action"}, listFields...)}
	add := func(action string, rows [][]string) {
		for _, row := range rows {
			t.Rows = append(t.Rows, append([]string{action}, row...))
		}
	}
	var totals sizes
	installed := map[string]bool{}
	for name := range explicit {
		installed[name] = true
	}
	installs := 0
	previewInstall := func(action string, names, aurNames []string, o pkgmgr.InstallOptions) {
		if len(names)+len(aurNames) == 0 {
			return
		}
		targets := map[string]bool{}
		for _, name := range append(append([]string{}, names...), aurNames...) {
			targets[name] = true
		}
		previewed, s, ok := a.preview(names, aurNames, o, installed)
		if !ok {
			previewed = a.namesTable(append(append([]string{}, names...), aurNames...))
		}
		totals.merge(s)
		shown := map[string]bool{}
		for _, row := range previewed.Rows {
			installs++
			if targets[row[0]] {
				add(action, [][]string{row})
				shown[row[0]] = true
			} else {
				totals.dependencies++
			}
		}
		// A package the preview left out, as the AUR's may, still shows.
		for _, name := range append(append([]string{}, names...), aurNames...) {
			if !shown[name] {
				installs++
				totals.unknown++
				add(action, a.namesTable([]string{name}).Rows)
			}
		}
	}
	previewInstall("install", install, aurInstall, pkgmgr.InstallOptions{})
	previewInstall("install-dep", installDep, aurInstallDep, pkgmgr.InstallOptions{AsDeps: true})
	add("mark", a.inventoryRows(mark, inventory))
	add("mark-dep", a.inventoryRows(markDep, inventory))
	var remove []string
	if o.prune && len(drift) > 0 {
		// What removing them, with what only they need, takes; the
		// packages something else needs stay, as dependencies.
		removable := a.removable(drift)
		remove = removable
		if records, err := b.PreviewRemove(removable, false); err == nil && len(removable) > 0 {
			rt, _, _ := a.previewTable(records, nil, true)
			add("remove", rt.Rows)
		}
		var kept []string
		for _, name := range drift {
			if !contains(removable, name) {
				kept = append(kept, name)
			}
		}
		add("keep", a.inventoryRows(kept, inventory))
	} else {
		add("drift", a.inventoryRows(drift, inventory))
	}
	for _, p := range plan.problems {
		description := p.item.Source
		if len(p.candidates) > 0 {
			description += ": one of " + strings.Join(p.candidates, " ")
		}
		row := make([]string, len(listFields))
		row[0] = p.item.Name
		row[5] = description
		add(p.kind, [][]string{row})
	}

	changes := len(install) + len(aurInstall) + len(installDep) + len(aurInstallDep) + len(mark) +
		len(markDep) + len(remove)
	if len(t.Rows) > 0 {
		order := map[string]int{"install": 0, "install-dep": 1, "mark": 2, "mark-dep": 3, "remove": 4,
			"keep": 5, "drift": 6, "absent": 7, "ambiguous": 8, "unknown": 9}
		if a.previewSort != "" {
			a.sortBy(t.Rows, a.previewSort)
		}
		sort.SliceStable(t.Rows, func(i, j int) bool { return order[t.Rows[i][0]] < order[t.Rows[j][0]] })
		columns := a.columnsFor("", "action name version repository size description")
		if code := a.done(a.render(t, false, columns)); code != exitOK {
			return code
		}
		if installs > 0 {
			if a.ui.Format == ui.Human {
				a.renderTo(a.ui.Err, totals.table(installs), true, "")
			} else {
				a.ui.Info("%s", totals.summary())
			}
		}
	}
	if code := a.saveMap(plan, m, mapFile); code != exitOK {
		return code
	}
	partial := exitOK
	for _, p := range plan.problems {
		if p.kind != "absent" {
			partial = exitPartial
		}
	}
	if changes == 0 {
		note := ""
		if len(drift) > 0 {
			note = fmt.Sprintf("; %d installed but not declared: upkg apply --prune removes them", len(drift))
		}
		a.ui.Info("Up to date: %d packages declared for %s%s.", len(plan.names)+len(plan.aurNames), plan.host, note)
		return partial
	}
	if !a.runner.DryRun && !a.opts.yes && !a.ui.Confirm(a.runner.In, "Proceed with these changes?") {
		return exitUsage
	}
	saved := a.runner.Rewrite
	a.runner.Rewrite = pkgmgr.Yes
	defer func() { a.runner.Rewrite = saved }()
	for _, step := range []struct {
		names, aurNames []string
		o               pkgmgr.InstallOptions
	}{
		{install, aurInstall, pkgmgr.InstallOptions{}},
		{installDep, aurInstallDep, pkgmgr.InstallOptions{AsDeps: true}},
	} {
		if len(step.names) > 0 {
			if err := b.Install(a.runner, step.names, step.o); err != nil {
				return a.failure(err)
			}
		}
		if len(step.aurNames) > 0 {
			if aur, ok := b.(aurBackend); ok {
				a.runner.Rewrite = saved // the helper asks, as it builds
				if err := aur.InstallAUR(a.runner, step.aurNames, step.o); err != nil {
					return a.failure(err)
				}
				a.runner.Rewrite = pkgmgr.Yes
			}
		}
	}
	for _, step := range []struct {
		names  []string
		asDeps bool
	}{{mark, false}, {markDep, true}} {
		if len(step.names) > 0 {
			if err := b.Mark(a.runner, step.names, step.asDeps); err != nil {
				return a.failure(err)
			}
		}
	}
	if o.prune && len(drift) > 0 {
		if err := b.Mark(a.runner, drift, true); err != nil {
			return a.failure(err)
		}
		if len(remove) > 0 {
			if err := b.Remove(a.runner, remove, false); err != nil {
				return a.failure(err)
			}
		}
	}
	return partial
}

// removable returns the packages among names that can go without others
// that need them: all of them, when the package manager's preview takes
// them together, else each that it takes alone.
func (a *app) removable(names []string) []string {
	b := a.backend()
	if _, err := b.PreviewRemove(names, false); err == nil {
		return names
	}
	var ok []string
	for _, name := range names {
		if _, err := b.PreviewRemove([]string{name}, false); err == nil {
			ok = append(ok, name)
		}
	}
	return ok
}

// inventoryRows returns ls's rows of installed packages.
func (a *app) inventoryRows(names []string, inventory map[string][]string) [][]string {
	var records pkgmgr.Records
	for _, name := range names {
		if r, ok := inventory[name]; ok {
			records = append(records, r)
		}
	}
	if len(records) == 0 {
		return nil
	}
	return a.addPopularity(records, 6, false)
}

// namesTable returns ls's table of names alone, for a package manager
// that cannot preview.
func (a *app) namesTable(names []string) output.Table {
	t := output.Table{Fields: listFields}
	for _, name := range names {
		row := make([]string, len(listFields))
		row[0], row[4] = name, "yes"
		t.Rows = append(t.Rows, row)
	}
	return t
}

func contains(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// saveMap writes packages.map when resolving changed it, in a dry run too:
// it records names, not the system's state, and resolving them again
// would take Repology's lookups again.
func (a *app) saveMap(plan applyPlan, m *pkgmap.Map, file string) int {
	if !plan.changed {
		return exitOK
	}
	var ids []string
	for _, e := range plan.added {
		ids = append(ids, e.ID)
	}
	if err := m.Write(file); err != nil {
		a.ui.Error("Cannot write %s: %v", file, err)
		return exitUnsupported
	}
	if len(ids) > 0 {
		a.ui.Info("Added %s to %s.", count(ids), file)
	}
	return exitOK
}

// reportProblems prints the declared names that do not resolve.
func (a *app) reportProblems(problems []problem) {
	for _, p := range problems {
		switch p.kind {
		case "ambiguous":
			a.ui.Error("%s (%s): ambiguous on %s: one of %s; set it in packages.map", p.item.Name, p.item.Source,
				a.system, strings.Join(p.candidates, " "))
		case "unknown":
			a.ui.Error("%s (%s): no such package here, nor a Repology project", p.item.Name, p.item.Source)
		}
	}
}

// resolveItems returns this system's packages of the declared items,
// through packages.map: each item's line, found by id, project, or
// package name, else made from Repology and added; and the items that do
// not resolve here.
func (a *app) resolveItems(m *pkgmap.Map, items []lists.Item) applyPlan {
	plan := applyPlan{ids: map[string]string{}, deps: map[string]bool{}}
	seen := map[string]bool{}
	for _, item := range items {
		e := a.findLine(m, item.Name)
		if e == nil {
			var p *problem
			e, p = a.newEntry(item)
			if p != nil {
				plan.problems = append(plan.problems, *p)
				if e == nil {
					continue
				}
			}
			m.Add(e)
			plan.added = append(plan.added, e)
			plan.changed = true
		}
		names, aur, p, changed := a.systemPackages(e, item)
		plan.changed = plan.changed || changed
		if p != nil {
			plan.problems = append(plan.problems, *p)
			continue
		}
		// A package wanted by one name and a dependency by another is wanted.
		for _, name := range names {
			if !seen[name] {
				seen[name] = true
				plan.names = append(plan.names, name)
				plan.ids[name] = e.ID
				plan.deps[name] = item.AsDeps
			} else if !item.AsDeps {
				plan.deps[name] = false
			}
		}
		for _, name := range aur {
			if !seen[name] {
				seen[name] = true
				plan.aurNames = append(plan.aurNames, name)
				plan.ids[name] = e.ID
				plan.deps[name] = item.AsDeps
			} else if !item.AsDeps {
				plan.deps[name] = false
			}
		}
	}
	return plan
}

// findLine returns a name's line in packages.map, as Find does, but not a
// line found by its project when this system has a package of that very
// name: linux and linux-lts share a project, and are not the same.
func (a *app) findLine(m *pkgmap.Map, name string) *pkgmap.Entry {
	e := m.Find(name)
	if e == nil || e.ID == name || contains(e.Names(), name) {
		return e
	}
	if a.backend().Has(name) {
		return nil
	}
	return e
}

// systemPackages returns a line's packages on this system, and on Arch
// the AUR's when Arch has none; it resolves this system's field first when
// the line lacks it, and reports whether that changed the line.
func (a *app) systemPackages(e *pkgmap.Entry, item lists.Item) (names, aur []string, p *problem, changed bool) {
	// A line naming an AUR package but no Arch one is the AUR's.
	if a.system == "arch" && !e.Get("arch").Resolved() && len(e.Get("aur").Names) > 0 {
		return nil, e.Get("aur").Names, nil, false
	}
	v := e.Get(a.system)
	var unresolved *problem
	if !v.Resolved() {
		if nv, pr := a.resolveField(e, a.system); pr != nil {
			unresolved = pr
		} else {
			changed = e.Set(a.system, nv)
			v = e.Get(a.system)
			if !v.Resolved() {
				v = nv // a pinned line keeps its own, unresolved
			}
		}
	}
	if a.system == "arch" && len(v.Names) == 0 {
		if !e.Get("aur").Resolved() {
			if av, pr := a.resolveField(e, "aur"); pr == nil {
				changed = e.Set("aur", av) || changed
			}
		}
		if av := e.Get("aur"); len(av.Names) > 0 {
			return nil, av.Names, nil, changed
		}
	}
	if unresolved != nil {
		unresolved.item = item
		return nil, nil, unresolved, changed
	}
	if len(v.Names) == 0 {
		return nil, nil, &problem{item: item, kind: "absent"}, changed
	}
	return v.Names, nil, nil, changed
}

// resolveField resolves a line's packages on a system: from its project,
// else by its id when this system has a package of that name.
func (a *app) resolveField(e *pkgmap.Entry, field string) (pkgmap.Value, *problem) {
	if field == a.system && a.backend().Has(e.ID) && e.Repology == "" {
		return pkgmap.Value{Names: []string{e.ID}}, nil
	}
	if e.Repology == "" && a.settings.Enabled("repology.enabled") {
		e.Repology = a.findProject(e)
	}
	if e.Repology != "" && a.settings.Enabled("repology.enabled") {
		packages := a.repology().Project(e.Repology)
		if len(packages) > 0 {
			archName := firstName(e.Get("arch"))
			name, candidates, sure := repology.Choose(packages, a.repologyRepoIn(field, packages), e.Repology, archName)
			if !sure {
				return pkgmap.Value{}, &problem{kind: "ambiguous", candidates: candidates}
			}
			if name == "" {
				return pkgmap.Value{Absent: true}, nil
			}
			return pkgmap.Value{Names: []string{name}}, nil
		}
	}
	if field == a.system && a.backend().Has(e.ID) {
		return pkgmap.Value{Names: []string{e.ID}}, nil
	}
	if field == "aur" {
		if aur, ok := a.backend().(aurBackend); ok && aur.HasAUR(e.ID) {
			return pkgmap.Value{Names: []string{e.ID}}, nil
		}
	}
	if e.Repology == "" {
		return pkgmap.Value{}, &problem{kind: "unknown"}
	}
	return pkgmap.Value{Absent: true}, nil
}

func firstName(v pkgmap.Value) string {
	if len(v.Names) > 0 {
		return v.Names[0]
	}
	return ""
}

// newEntry makes the line of a name packages.map lacks: its Repology
// project, found from the name as this system's, Arch's, or the AUR's
// package, or as a project; and every system's packages Repology is sure
// of. Without a project, a package this system has by that name makes a
// line of it alone. A name nothing knows is a problem, with no line.
func (a *app) newEntry(item lists.Item) (*pkgmap.Entry, *problem) {
	e := &pkgmap.Entry{ID: item.Name, Systems: map[string]pkgmap.Value{}}
	// A package this system has by that name is that one, here; the other
	// systems' are found when a host of theirs needs them.
	if a.backend().Has(item.Name) {
		e.Systems[a.system] = pkgmap.Value{Names: []string{item.Name}}
		return e, nil
	}
	project := ""
	if a.settings.Enabled("repology.enabled") {
		a.ui.Info("Looking up %s on Repology...", item.Name)
		r := a.repology()
		for _, column := range uniqueStrings([]string{a.system, "arch", "aur"}) {
			if project = r.Redirect(a.repologyRepo(column), item.Name); project != "" {
				break
			}
		}
		if project == "" && len(r.Project(item.Name)) > 0 {
			project = item.Name
		}
	}
	if project == "" {
		v, p := a.resolveField(e, a.system)
		if p != nil {
			if a.system == "arch" {
				if av, ap := a.resolveField(e, "aur"); ap == nil {
					e.Systems["aur"] = av
					return e, nil
				}
			}
			p.item = item
			return nil, p
		}
		e.Systems[a.system] = v
		return e, nil
	}
	e.Repology = project
	packages := a.repology().Project(project)
	archName := ""
	if name, _, sure := repology.Choose(packages, "arch", project, item.Name); sure {
		archName = name
	}
	for _, system := range pkgmap.Systems {
		name, _, sure := repology.Choose(packages, a.repologyRepoIn(system, packages), project, archName)
		if !sure {
			continue // settled when a host of that system needs it
		}
		if system == "aur" && archName != "" {
			continue // an AUR name is no use where Arch has the package
		}
		if name == "" {
			e.Systems[system] = pkgmap.Value{Absent: true}
		} else {
			e.Systems[system] = pkgmap.Value{Names: []string{name}}
		}
	}
	return e, nil
}

// findProject returns a line's Repology project, found from the packages
// it names, its Arch name first, else from its id: as a package of some
// system, or as a project.
func (a *app) findProject(e *pkgmap.Entry) string {
	r := a.repology()
	for _, column := range pkgmap.Systems {
		for _, name := range e.Get(column).Names {
			if project := r.Redirect(a.repologyRepo(column), name); project != "" {
				return project
			}
		}
	}
	for _, column := range uniqueStrings([]string{a.system, "arch", "aur"}) {
		if project := r.Redirect(a.repologyRepo(column), e.ID); project != "" {
			return project
		}
	}
	if len(r.Project(e.ID)) > 0 {
		return e.ID
	}
	return ""
}

// refreshMap re-resolves every line with a project from Repology: its
// unpinned fields; ids, pinned lines and fields, and lines without a
// project stay as they are.
func (a *app) refreshMap(m *pkgmap.Map) {
	for _, e := range m.Entries() {
		if e.Pinned {
			continue
		}
		if e.Repology == "" && a.settings.Enabled("repology.enabled") {
			e.Repology = a.findProject(e)
		}
		if e.Repology == "" {
			continue
		}
		for _, system := range pkgmap.Systems {
			if system == "aur" && len(e.Get("arch").Names) > 0 {
				continue
			}
			if v, p := a.resolveField(e, system); p == nil {
				e.Set(system, v)
			}
		}
	}
}

func uniqueStrings(words []string) []string {
	var out []string
	for _, w := range words {
		if !contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}
