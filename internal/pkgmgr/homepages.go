package pkgmgr

import (
	"strings"

	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/popularity"
)

// Homepager is a backend that knows packages' homepages, and on Arch their
// pages on its site.
type Homepager interface {
	// AllHomepages returns every installable package's.
	AllHomepages() map[string]popularity.Homepage
	// Homepages returns those of some packages, the most relevant first:
	// what the backend's files hold for all of them, and what its package
	// manager answers for up to Lookups of the others.
	Homepages(names []string) map[string]popularity.Homepage
}

// Lookups is the most packages Homepages asks a package manager about: on
// Void a process each.
const Lookups = 200

// atMost returns the first Lookups names.
func atMost(names []string) []string {
	if len(names) > Lookups {
		return names[:Lookups]
	}
	return names
}

// pacmanHomepages reads pacman -Si's blocks: each package's page, from its
// repository and architecture, and its URL.
func pacmanHomepages(out string) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	var repo, name, arch string
	for _, line := range lines(out) {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "Repository":
			repo = value
		case "Name":
			name = value
		case "Architecture":
			arch = value
		case "URL":
			if value == "None" {
				value = ""
			}
			pages[name] = popularity.Homepage{
				Page: "https://archlinux.org/packages/" + repo + "/" + arch + "/" + name + "/",
				Home: value,
			}
		}
	}
	return pages
}

func (b *arch) AllHomepages() map[string]popularity.Homepage {
	return pacmanHomepages(b.pacmanInfo())
}

// Homepages reads the index, when it is current, and the AUR's dump,
// which hold every package's; it asks pacman, then the AUR in one request,
// only for the others, up to Lookups.
func (b *arch) Homepages(names []string) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	if first, ok := b.repositoryRows(names); ok {
		for name, row := range first {
			// archlinux.org sends x86_64 to any for packages built for any.
			pages[name] = popularity.Homepage{
				Page: "https://archlinux.org/packages/" + row[index.Repository] + "/x86_64/" + name + "/",
				Home: row[index.URL],
			}
		}
	}
	aurLines, _ := b.aurLines(missingFrom(pages, names))
	for name, row := range aurLines {
		pages[name] = popularity.Homepage{Home: row[index.URL]}
	}
	if others := atMost(missingFrom(pages, names)); len(others) > 0 {
		out, _ := quiet(append([]string{"pacman", "-Si", "--"}, others...)...)
		for name, page := range pacmanHomepages(out) {
			pages[name] = page
		}
	}
	for _, p := range b.aur.Info(atMost(missingFrom(pages, names))) {
		pages[p.Name] = popularity.Homepage{Home: p.URL}
	}
	return pages
}

// missingFrom returns the names without a page.
func missingFrom(pages map[string]popularity.Homepage, names []string) []string {
	var missing []string
	for _, name := range names {
		if _, ok := pages[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

func (b *void) AllHomepages() map[string]popularity.Homepage {
	out, _ := quiet("xbps-query", "-Rs", "", "-p", "homepage")
	pages := map[string]popularity.Homepage{}
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) >= 2 {
			name, _ := splitPkgver(strings.TrimSuffix(f[0], ":"))
			pages[name] = popularity.Homepage{Home: f[1]}
		}
	}
	return pages
}

func (b *void) Homepages(names []string) map[string]popularity.Homepage {
	return indexHomepages(b.env.Cache, names, b.xbpsHomepages)
}

func (b *void) xbpsHomepages(names []string) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	for _, name := range atMost(names) {
		out, _ := quiet("xbps-query", "-R", "-p", "homepage", name)
		if home := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]); home != "" {
			pages[name] = popularity.Homepage{Home: home}
		}
	}
	return pages
}

// debianHomepages reads Package and Homepage fields; the first wins.
func debianHomepages(out string) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	name := ""
	for _, line := range lines(out) {
		switch {
		case strings.HasPrefix(line, "Package: "):
			name = strings.TrimPrefix(line, "Package: ")
		case strings.HasPrefix(line, "Homepage: "):
			if _, seen := pages[name]; !seen {
				pages[name] = popularity.Homepage{Home: strings.TrimPrefix(line, "Homepage: ")}
			}
		}
	}
	return pages
}

func (b *debian) AllHomepages() map[string]popularity.Homepage {
	out, _ := quiet("apt-cache", "dumpavail")
	return debianHomepages(out)
}

func (b *debian) Homepages(names []string) map[string]popularity.Homepage {
	return indexHomepages(b.env.Cache, names, b.aptHomepages)
}

func (b *debian) aptHomepages(names []string) map[string]popularity.Homepage {
	out, _ := quiet(append([]string{"apt-cache", "show", "--no-all-versions", "--"}, atMost(names)...)...)
	return debianHomepages(out)
}

func fedoraHomepages(out string) map[string]popularity.Homepage {
	pages := map[string]popularity.Homepage{}
	for _, f := range tabbed(out) {
		if len(f) >= 3 && f[2] != "" {
			pages[f[0]] = popularity.Homepage{Home: f[2]}
		}
	}
	return pages
}

func (b *fedora) AllHomepages() map[string]popularity.Homepage {
	out, _ := quiet("dnf", "repoquery", "--quiet", "--qf", "%{name}\t\t%{url}\n")
	return fedoraHomepages(out)
}

func (b *fedora) Homepages(names []string) map[string]popularity.Homepage {
	return indexHomepages(b.env.Cache, names, b.dnfHomepages)
}

func (b *fedora) dnfHomepages(names []string) map[string]popularity.Homepage {
	out, _ := quiet(append([]string{"dnf", "repoquery", "--quiet", "--latest-limit", "1",
		"--qf", "%{name}\t\t%{url}\n", "--"}, atMost(names)...)...)
	return fedoraHomepages(out)
}
