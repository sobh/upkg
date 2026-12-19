package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/output"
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
		Cache:    a.settings.Or("UPKG_CACHE", defaultCache),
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
		return output.Text(a.ui.Out, t)
	case ui.JSON:
		return output.JSON(a.ui.Out, t)
	}
	if details {
		return output.Details(a.ui.Out, t, a.ui.Style)
	}
	return output.Human(a.ui.Out, t, a.ui.Style)
}

// catalogLinks adds, in human output, the _url and _src columns: each
// row's website, else its source repository, and its source repository,
// from the catalog, found by the row's id or this system's name.
func (a *app) catalogLinks(t, cat output.Table, key string) output.Table {
	if !a.ui.Style.Links {
		return t
	}
	site, source := map[string]string{}, map[string]string{}
	for _, row := range cat.Rows {
		url, repo := cat.Get(row, "url"), cat.Get(row, "repo")
		if url == "" {
			url = repo
		}
		if url == "" {
			continue
		}
		names := append([]string{row[0]}, strings.Fields(cat.Get(row, a.system))...)
		for _, name := range names {
			if _, seen := site[name]; !seen {
				site[name], source[name] = url, repo
			}
		}
	}
	linked := output.Table{Fields: append(append([]string{}, t.Fields...), "_url", "_src")}
	for _, row := range t.Rows {
		name := t.Get(row, key)
		linked.Rows = append(linked.Rows, append(append([]string{}, row...), site[name], source[name]))
	}
	return linked
}

// runCatalog runs catalog SUBCOMMAND.
func (a *app) runCatalog(args []string) int {
	word := ""
	if len(args) > 0 {
		word, args = args[0], args[1:]
	}
	sub, err := expandCommand(word, []string{"show", "search", "ids", "check", "update", "rank", "sync", "schedule", "clean"})
	if err != nil {
		a.ui.Error("%v", err)
		return exitUsage
	}
	switch sub {
	case "show":
		return a.catalogShow(args)
	case "search":
		if len(args) != 1 {
			a.ui.Error("catalog search needs one term.")
			return exitUsage
		}
		return a.catalogSearch(args[0])
	case "ids":
		return a.catalogIDs(args)
	case "check":
		return a.catalogCheck()
	}
	a.ui.Error("catalog %s is not ported to Go yet; use the shell version, ./upkg.", sub)
	return exitUnsupported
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
	t = a.catalogLinks(t, cat, "id")
	columns := a.columnsFor(a.settings.Get("UPKG_SHOW_COLUMNS"),
		"id name category "+a.system+" rank rank_per_loc description")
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
func (a *app) catalogSearch(term string) int {
	cat, err := a.locations().Load()
	if err != nil {
		return a.fail(err)
	}
	term = strings.ToLower(term)
	t := output.Table{Fields: []string{"id", "description"}}
	for _, row := range cat.Rows {
		text := strings.ToLower(strings.Join([]string{row[0], cat.Get(row, "name"),
			cat.Get(row, "description"), cat.Get(row, "category"), cat.Get(row, "tags")}, " "))
		if strings.Contains(text, term) {
			t.Rows = append(t.Rows, []string{row[0], cat.Get(row, "description")})
		}
	}
	return a.done(a.render(t, false, a.opts.columns))
}

// catalogIDs prints the ids, or those starting with a prefix; with -d,
// each with its description.
func (a *app) catalogIDs(args []string) int {
	describe := false
	if len(args) > 0 && args[0] == "-d" {
		describe, args = true, args[1:]
	}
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
func (a *app) catalogCheck() int {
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

// runGroup runs group [SUBCOMMAND]: alone, the groups and their numbers of
// packages.
func (a *app) runGroup(args []string) int {
	l := a.locations()
	if len(args) == 0 {
		t := output.Table{Fields: []string{"group", "packages"}}
		for _, name := range l.GroupNames() {
			ids, _ := l.GroupIDs(name)
			t.Rows = append(t.Rows, []string{name, strconv.Itoa(len(ids))})
		}
		return a.done(a.render(t, false, a.opts.columns))
	}
	sub, err := expandCommand(args[0], []string{"install", "list", "show"})
	if err != nil {
		a.ui.Error("%v", err)
		return exitUsage
	}
	args = args[1:]
	column := a.system
	if sub == "list" && len(args) > 0 && args[0] == "-s" {
		if len(args) < 2 {
			a.ui.Error("-s needs a column.")
			return exitUsage
		}
		column, args = args[1], args[2:]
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
		a.ui.Error("Not in the catalog: %s ", strings.Join(unknown, " "))
		return exitUnsupported
	}
	switch sub {
	case "show":
		return a.catalogShow(ids)
	case "install":
		if a.backend() == nil {
			a.ui.Error("group install on %s is not ported to Go yet; use the shell version, ./upkg.", a.system)
			return exitUnsupported
		}
		return a.groupInstall(ids)
	}
	// list: each id and its names in the column; ids without any left out.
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
