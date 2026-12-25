package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/ui"
)

// defaultCache is the system-wide cache, which catalog sync keeps.
const defaultCache = "/var/cache/upkg"

// locations returns where the catalog and the groups live.
func (a *app) locations() catalog.Locations {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		exeDir = filepath.Dir(exe)
	}
	config := a.env["XDG_CONFIG_HOME"]
	if config == "" {
		config = filepath.Join(a.env["HOME"], ".config")
	}
	return catalog.Locations{
		Override: a.settings.Get("UPKG_CATALOG"),
		ExeDir:   exeDir,
		Cache:    a.cacheDir(),
		Config:   config,
		Groups:   a.settings.Get("UPKG_GROUPS"),
	}
}

// fail prints an error and returns its exit code: a catalog.Error's, else
// exitUnsupported.
func (a *app) fail(err error) int {
	if e, ok := err.(*catalog.Error); ok {
		a.ui.Error("%s", e.Message)
		return e.Code
	}
	a.ui.Error("%v", err)
	return exitUnsupported
}

// columnsFor returns the columns to show: -c, else for human output the
// setting, else the default; else none, so that text and json keep every
// field.
func (a *app) columnsFor(setting, fallback string) string {
	if a.opts.columns != "" {
		return a.opts.columns
	}
	if a.ui.Format == ui.Human {
		if setting != "" {
			return setting
		}
		return fallback
	}
	return ""
}

// render prints a table in the output format, with the columns chosen,
// naming the unknown ones.
func (a *app) render(t output.Table, details bool, columns string) error {
	return a.renderTo(a.ui.Out, t, details, columns)
}

// renderTo renders a table, as render does, to w.
func (a *app) renderTo(w io.Writer, t output.Table, details bool, columns string) error {
	if a.ui.Format == ui.Human {
		t = markOutdated(t)
	}
	if columns != "" {
		names := strings.FieldsFunc(columns, func(r rune) bool { return r == ',' || r == ' ' })
		selected, unknown := output.Select(t, names)
		if len(unknown) > 0 {
			var shown []string
			for _, name := range t.Fields {
				if !strings.HasPrefix(name, "_") {
					shown = append(shown, name)
				}
			}
			fmt.Fprintf(os.Stderr, "upkg: error: No such column: %s; the columns: %s\n",
				strings.Join(unknown, " "), strings.Join(shown, ", "))
		}
		t = selected
	}
	switch a.ui.Format {
	case ui.Text:
		return output.Text(w, t)
	case ui.JSON:
		return output.JSON(w, t)
	}
	t = a.addLinks(t)
	if details {
		return output.Details(w, t, a.ui.Style)
	}
	return output.Human(w, t, a.ui.Style)
}

// catalogShow prints catalog rows, all or those of ids, with every field
// and the rank per 10,000 lines of code.
func (a *app) catalogShow(ids []string) int {
	cat, err := a.locations().Load()
	if err != nil {
		return a.fail(err)
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	t := output.Table{Fields: append(append([]string{}, cat.Fields...), "rank_per_loc")}
	for _, row := range cat.Rows {
		if len(wanted) > 0 && !wanted[row[0]] {
			continue
		}
		t.Rows = append(t.Rows, append(append([]string{}, row...), rankPerLoc(cat.Get(row, "rank"), cat.Get(row, "loc"))))
	}
	columns := a.columnsFor(a.settings.Get("UPKG_SHOW_COLUMNS"),
		"id name category "+a.column+" rank rank_per_loc description")
	return a.done(a.render(t, false, columns))
}

// rankPerLoc returns the rank per 10,000 lines of code, or "".
func rankPerLoc(rank, loc string) string {
	r, err1 := strconv.ParseFloat(rank, 64)
	l, err2 := strconv.ParseFloat(loc, 64)
	if rank == "" || err1 != nil || err2 != nil || l <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f", r/(l/10000))
}

// catalogSearch prints the ids whose id, name, description, category, or
// tags contain the term, ignoring case.
func (a *app) catalogSearch(terms []string) int {
	if len(terms) == 0 {
		return a.usage("%s needs at least one term.", a.name())
	}
	cat, err := a.locations().Load()
	if err != nil {
		return a.fail(err)
	}
	t := output.Table{Fields: []string{"id", "description"}}
	for _, row := range cat.Rows {
		text := strings.Join([]string{row[0], cat.Get(row, "name"),
			cat.Get(row, "description"), cat.Get(row, "category"), cat.Get(row, "tags")}, " ")
		if hasTerms(text, terms) {
			t.Rows = append(t.Rows, []string{row[0], cat.Get(row, "description")})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// catalogIDs prints the ids, or those starting with a prefix; with -d,
// each with its description.
func (a *app) catalogIDs(args []string, describe bool) int {
	prefix := ""
	if len(args) > 0 {
		prefix = args[0]
	}
	cat, err := a.locations().Load()
	if err != nil {
		return a.fail(err)
	}
	t := output.Table{Fields: []string{"id"}}
	if describe {
		t.Fields = append(t.Fields, "description")
	}
	for _, row := range cat.Rows {
		if !strings.HasPrefix(row[0], prefix) {
			continue
		}
		if describe {
			t.Rows = append(t.Rows, []string{row[0], cat.Get(row, "description")})
		} else {
			t.Rows = append(t.Rows, []string{row[0]})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// catalogCheck checks the package files.
func (a *app) catalogCheck(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	files, err := a.locations().Files()
	if err != nil {
		return a.fail(err)
	}
	problems := catalog.Check(files)
	for _, problem := range problems {
		fmt.Fprintf(os.Stderr, "upkg: error: %s\n", problem)
	}
	if len(problems) > 0 {
		return exitUsage
	}
	a.ui.Info("The catalog is fine: %d packages.", len(files))
	return exitOK
}

// catalogTags prints the tags and their numbers of packages, in name order.
func (a *app) catalogTags(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	cat, err := a.locations().Load()
	if err != nil {
		return a.fail(err)
	}
	count := map[string]int{}
	for _, row := range cat.Rows {
		for _, tag := range strings.Split(cat.Get(row, "tags"), ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				count[tag]++
			}
		}
	}
	t := output.Table{Fields: []string{"tag", "packages"}}
	for _, tag := range slices.Sorted(maps.Keys(count)) {
		t.Rows = append(t.Rows, []string{tag, strconv.Itoa(count[tag])})
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// groupList prints the groups and their numbers of packages.
func (a *app) groupList() int {
	l := a.locations()
	t := output.Table{Fields: []string{"group", "packages"}}
	for _, name := range l.GroupNames() {
		ids, _ := l.GroupIDs(name)
		t.Rows = append(t.Rows, []string{name, strconv.Itoa(len(ids))})
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// group runs group add, packages, and show on the packages of groups;
// packages prints their names in a column, UPKG_SYSTEM's by default.
func (a *app) group(sub string, args []string, column string) int {
	if len(args) == 0 {
		return a.usage("%s needs at least one group.", a.name())
	}
	l := a.locations()
	if column == "" {
		column = a.column
	}
	ids, err := l.GroupIDs(args...)
	if err != nil {
		return a.fail(err)
	}
	cat, err := l.Load()
	if err != nil {
		return a.fail(err)
	}
	if unknown := catalog.Unknown(cat, ids); len(unknown) > 0 {
		a.ui.Error("Not in the catalog: %s", strings.Join(unknown, " "))
		return exitUnsupported
	}
	switch sub {
	case "show":
		return a.catalogShow(ids)
	case "install":
		return a.installIDs(ids, pkgmgr.InstallOptions{})
	}
	// packages: each id and its names in the column; ids without any left out.
	t := output.Table{Fields: []string{"id", column}}
	cells := map[string]string{}
	for _, row := range cat.Rows {
		cells[row[0]] = cat.Get(row, column)
	}
	for _, id := range ids {
		if cells[id] != "" {
			t.Rows = append(t.Rows, []string{id, cells[id]})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// done returns the exit code of a rendering.
func (a *app) done(err error) int {
	if err != nil {
		a.ui.Error("%v", err)
		return exitFailed
	}
	return exitOK
}
