package pkgmgr

import (
	"strings"

	"github.com/sobh/upkg/internal/popularity"
)

// Homepager is a backend that knows packages' homepages, and on Arch their
// pages on its site.
type Homepager interface {
	// AllHomepages returns every installable package's.
	AllHomepages() map[string]popularity.Homepage
	// Homepages returns those of some packages.
	Homepages(names []string) map[string]popularity.Homepage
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
	out, _ := quiet("pacman", "-Si")
	return pacmanHomepages(out)
}

// Homepages asks pacman, then the AUR for the others, in one request.
func (b *arch) Homepages(names []string) map[string]popularity.Homepage {
	out, _ := quiet(append([]string{"pacman", "-Si", "--"}, names...)...)
	pages := pacmanHomepages(out)
	var others []string
	for _, name := range names {
		if _, ok := pages[name]; !ok {
			others = append(others, name)
		}
	}
	for _, p := range b.aur.Info(others) {
		pages[p.Name] = popularity.Homepage{Home: p.URL}
	}
	return pages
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
	pages := map[string]popularity.Homepage{}
	for _, name := range names {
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
	out, _ := quiet(append([]string{"apt-cache", "show", "--no-all-versions", "--"}, names...)...)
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
	out, _ := quiet(append([]string{"dnf", "repoquery", "--quiet", "--latest-limit", "1",
		"--qf", "%{name}\t\t%{url}\n", "--"}, names...)...)
	return fedoraHomepages(out)
}
