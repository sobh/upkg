package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/popularity"
)

// addDerived fills the fields upkg works out from others, where a table
// has them: origin, from the repository, and worth, from rank and size.
func (a *app) addDerived(t output.Table) {
	a.addOrigins(t)
	addWorth(t)
}

// addWorth fills a table's worth, where it has one and it is empty: rank
// per log of size, rank ÷ log₂(size in KiB), one decimal; sizes under
// 2 KiB as 2, so that the divisor is never under 1. Empty without a rank or
// a size. Rows short of it are lengthened, in place.
func addWorth(t output.Table) {
	worth, rank, size := slices.Index(t.Fields, "worth"), slices.Index(t.Fields, "rank"), slices.Index(t.Fields, "size")
	if worth < 0 || rank < 0 || size < 0 {
		return
	}
	for r, row := range t.Rows {
		for len(row) < len(t.Fields) {
			row = append(row, "")
		}
		if row[worth] == "" {
			row[worth] = worthOf(row[rank], row[size])
		}
		t.Rows[r] = row
	}
}

// worthOf returns a rank's worth for a size in bytes, as addWorth works it
// out: "" without either.
func worthOf(rank, size string) string {
	r, err := strconv.ParseFloat(rank, 64)
	if err != nil {
		return ""
	}
	bytes, err := strconv.ParseFloat(size, 64)
	if err != nil || bytes <= 0 {
		return ""
	}
	return strconv.FormatFloat(r/math.Log2(max(bytes/1024, 2)), 'f', 1, 64)
}

// addOrigins fills a table's origin, where it has one and it is empty, from
// each row's repository, as this system tells where a package comes from;
// rows short of the origin are lengthened, in place.
func (a *app) addOrigins(t output.Table) {
	origin, repository := slices.Index(t.Fields, "origin"), slices.Index(t.Fields, "repository")
	if origin < 0 || repository < 0 {
		return
	}
	for r, row := range t.Rows {
		for len(row) < len(t.Fields) {
			row = append(row, "")
		}
		if row[origin] == "" {
			row[origin] = pkgmgr.Origin(a.system, row[repository])
		}
		t.Rows[r] = row
	}
}

// markOutdated copies the outdated field into a hidden _outdated column,
// which colors the version red whichever columns are shown; and the
// repository into _repository, which links the origin to the package's
// page whichever are.
func markOutdated(t output.Table) output.Table {
	return hide(hide(t, "outdated"), "repository")
}

// hide copies a field into a hidden column, _FIELD, kept whichever columns
// are shown.
func hide(t output.Table, field string) output.Table {
	column := slices.Index(t.Fields, field)
	if column < 0 {
		return t
	}
	marked := output.Table{Fields: append(append([]string{}, t.Fields...), "_"+field)}
	for _, row := range t.Rows {
		value := ""
		if column < len(row) {
			value = row[column]
		}
		marked.Rows = append(marked.Rows, append(append([]string{}, row...), value))
	}
	return marked
}

// addLinks adds, in human output, the link columns: _url, each row's
// website, and _src, its source repository, from the homepage the index
// or the package manager knows, found by the row's name or package; and
// _pkg, its page on its repository's site, for rows with a repository.
func (a *app) addLinks(t output.Table) output.Table {
	if !a.ui.Style.Links {
		return t
	}
	key, lookupKey, repository := -1, -1, -1
	for i, name := range t.Fields {
		switch name {
		case "name", "package":
			if lookupKey < 0 {
				lookupKey = i
			}
			if key < 0 {
				key = i
			}
		case "id":
			if key < 0 {
				key = i
			}
		case "repository", "_repository":
			if repository < 0 {
				repository = i
			}
		}
	}
	// The index's links, else the package manager's.
	pages := map[string]popularity.Homepage{}
	sources := map[string]string{}
	if lookupKey >= 0 {
		var names, missing []string
		seen := map[string]bool{}
		for _, row := range t.Rows {
			if name := row[lookupKey]; name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		index := a.index(names)
		for _, name := range names {
			f, ok := index[name]
			if !ok {
				missing = append(missing, name)
				continue
			}
			pages[name] = popularity.Homepage{Page: at(f, indexPage), Home: at(f, indexHome)}
			if source := at(f, indexSource); source != "" {
				sources[name] = source
			}
		}
		// The most relevant first, which search may list last: the package
		// manager is asked about up to pkgmgr.Lookups of them.
		if a.relevantLast {
			slices.Reverse(missing)
		}
		if len(missing) > 0 {
			if b, ok := a.backend().(pkgmgr.Homepager); ok {
				for name, page := range b.Homepages(missing) {
					pages[name] = page
				}
			}
		}
	}
	linked := output.Table{Fields: append(append([]string{}, t.Fields...), "_url", "_src", "_pkg")}
	for _, row := range t.Rows {
		name := ""
		if key >= 0 {
			name = row[key]
		}
		url := pages[name].Home
		code, ok := sources[name]
		if !ok {
			code = popularity.ForgeRepository(pages[name].Home)
		}
		page := ""
		if repository >= 0 && row[repository] != "" {
			page = a.packagePage(name, row[repository], pages)
		}
		linked.Rows = append(linked.Rows, append(append([]string{}, row...), url, code, page))
	}
	return linked
}

// packagePage returns a package's page on its repository's site: the
// AUR's, else the one the package manager knows, else the system's search.
func (a *app) packagePage(name, repository string, pages map[string]popularity.Homepage) string {
	if repository == "aur" {
		return "https://aur.archlinux.org/packages/" + name
	}
	if page := pages[name].Page; page != "" {
		return page
	}
	switch a.system {
	case "void":
		return "https://voidlinux.org/packages/?arch=x86_64&q=" + name
	case "debian":
		return "https://packages.debian.org/" + name
	case "fedora":
		return "https://packages.fedoraproject.org/search?query=" + name
	}
	return ""
}
