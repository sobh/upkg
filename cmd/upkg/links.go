package main

import (
	"strings"

	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/popularity"
)

// linkLookups is the most rows a table asks the package manager about for
// their links.
const linkLookups = 200

// markOutdated copies the outdated field into a hidden _outdated column,
// which colors the version red whichever columns are shown.
func markOutdated(t output.Table) output.Table {
	column := -1
	for i, name := range t.Fields {
		if name == "outdated" {
			column = i
		}
	}
	if column < 0 {
		return t
	}
	marked := output.Table{Fields: append(append([]string{}, t.Fields...), "_outdated")}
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
// website, else its source repository, and _src, its source repository,
// from the catalog, found by the row's id, name, or package, else from the
// homepage the index or the package manager knows; and _pkg, its page on
// its repository's site, for rows with a repository.
func (a *app) addLinks(t output.Table) output.Table {
	if !a.ui.Style.Links {
		return t
	}
	key, lookupKey, repository := -1, -1, -1
	catalogRows := false
	for _, name := range t.Fields {
		catalogRows = catalogRows || name == "id"
	}
	for i, name := range t.Fields {
		switch name {
		case "name", "package":
			// A catalog row's name is its display name, not a package's:
			// its links come from the catalog.
			if catalogRows {
				continue
			}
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
		case "repository":
			repository = i
		}
	}
	// The index's links, else the package manager's, for up to linkLookups
	// rows.
	pages := map[string]popularity.Homepage{}
	sources := map[string]string{}
	if lookupKey >= 0 {
		var names, missing []string
		seen := map[string]bool{}
		for r, row := range t.Rows {
			if r >= linkLookups {
				break
			}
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
			get := func(i int) string {
				if i < len(f) {
					return f[i]
				}
				return ""
			}
			pages[name] = popularity.Homepage{Page: get(9), Home: get(7)}
			if get(8) != "" {
				sources[name] = get(8)
			}
		}
		if len(missing) > 0 {
			if b, ok := a.backend().(pkgmgr.Homepager); ok {
				for name, page := range b.Homepages(missing) {
					pages[name] = page
				}
			}
		}
	}
	site, source := map[string]string{}, map[string]string{}
	if cat := a.catalogTable(); cat != nil {
		for _, row := range cat.Rows {
			url, repo := cat.Get(row, "url"), cat.Get(row, "repo")
			if url == "" {
				url = repo
			}
			if url == "" {
				continue
			}
			site[row[0]], source[row[0]] = url, repo
			for _, name := range strings.Fields(cat.Get(row, a.system)) {
				if _, seen := site[name]; !seen {
					site[name], source[name] = url, repo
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
		url, ok := site[name]
		if !ok {
			url = pages[name].Home
		}
		code, ok := source[name]
		if !ok {
			code, ok = sources[name]
			if !ok {
				code = popularity.ForgeRepository(pages[name].Home)
			}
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
