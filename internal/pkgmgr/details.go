package pkgmgr

import (
	"net/http"
	"strings"
	"time"

	"github.com/sobh/upkg/internal/update"
)

var recipeClient = &http.Client{Timeout: 30 * time.Second}

// recipe fetches a build recipe and returns its URLs.
func recipe(address, base string) []string {
	return update.RecipeURLs(update.Fetch(recipeClient, address), base)
}

func (b *arch) Detail(name string) (update.Detail, bool) {
	records := parsePacmanInfo(func() string { out, _ := quiet("pacman", "-Si", "--", name); return out }())
	if len(records) == 0 {
		return update.Detail{}, false
	}
	r := records[0]
	return update.Detail{Description: r[7], URL: r[5], Size: r[3], License: r[4]}, true
}

// RecipeURLs reads the PKGBUILD of the package's base, from Arch's GitLab.
func (b *arch) RecipeURLs(name string) []string {
	base := name
	if out, ok := quiet("expac", "-S", "%e", name); ok {
		if f := strings.Fields(out); len(f) > 0 {
			base = f[0]
		}
	}
	return recipe("https://gitlab.archlinux.org/archlinux/packaging/packages/"+base+
		"/-/raw/main/PKGBUILD", base)
}

func (b *arch) AURDetail(name string) (update.Detail, bool) {
	found := b.aur.Info([]string{name})
	if len(found) == 0 {
		return update.Detail{}, false
	}
	p := found[0]
	return update.Detail{Description: p.Description, URL: p.URL, License: strings.Join(p.License, " ")}, true
}

func (b *arch) AURRecipeURLs(name string) []string {
	return recipe("https://aur.archlinux.org/cgit/aur.git/plain/PKGBUILD?h="+name, name)
}

func (b *void) Detail(name string) (update.Detail, bool) {
	out, ok := quiet("xbps-query", "-R", "-p", "short_desc,homepage,installed_size,license", name)
	if !ok {
		return update.Detail{}, false
	}
	v := strings.Split(out, "\n")
	for len(v) < 4 {
		v = append(v, "")
	}
	return update.Detail{Description: v[0], URL: v[1], Size: v[2], License: v[3]}, true
}

// RecipeURLs reads the template of the package's source package, from
// void-packages.
func (b *void) RecipeURLs(name string) []string {
	base := name
	if out, ok := quiet("xbps-query", "-R", "-p", "sourcepkg", name); ok && strings.TrimSpace(out) != "" {
		base = strings.TrimSpace(out)
	}
	return recipe("https://raw.githubusercontent.com/void-linux/void-packages/master/srcpkgs/"+
		base+"/template", base)
}

func (b *debian) Detail(name string) (update.Detail, bool) {
	records, _ := b.Info([]string{name})
	if len(records) == 0 {
		return update.Detail{}, false
	}
	r := records[0]
	return update.Detail{Description: r[7], URL: r[5], Size: r[3]}, true
}

// RecipeURLs: Debian has no recipe in a fixed place.
func (b *debian) RecipeURLs(string) []string { return nil }

func (b *fedora) Detail(name string) (update.Detail, bool) {
	out, ok := quiet("dnf", "repoquery", "--quiet", "--latest-limit", "1", "--queryformat",
		"%{summary}\t%{url}\t%{installsize}\t%{license}\n", name)
	if !ok {
		return update.Detail{}, false
	}
	lines := tabbed(out)
	if len(lines) == 0 || len(lines[0]) < 4 {
		return update.Detail{}, false
	}
	f := lines[0]
	size := f[2]
	if size != "" {
		size += " B"
	}
	return update.Detail{Description: f[0], URL: f[1], Size: size, License: f[3]}, true
}

// RecipeURLs reads the spec of the package's source package, from Fedora's
// dist-git.
func (b *fedora) RecipeURLs(name string) []string {
	base := name
	if out, ok := quiet("dnf", "repoquery", "--quiet", "--latest-limit", "1",
		"--queryformat", "%{source_name}\n", name); ok {
		if f := strings.Fields(out); len(f) > 0 {
			base = f[0]
		}
	}
	return recipe("https://src.fedoraproject.org/rpms/"+base+"/raw/rawhide/f/"+base+".spec", base)
}

func (b *openbsd) Detail(name string) (update.Detail, bool) { return update.Detail{}, false }

func (b *openbsd) RecipeURLs(string) []string { return nil }
