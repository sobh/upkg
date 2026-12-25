package pkgmgr

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/system"
)

// fakeDependents maps each package to those that depend on it.
type fakeDependents map[string][]string

func (f fakeDependents) Dependents(names []string) []string {
	var found []string
	for _, name := range names {
		found = append(found, f[name]...)
	}
	return found
}

// Cascade follows the dependents of dependents, each once, even in a loop.
func TestCascade(t *testing.T) {
	f := fakeDependents{"raylib": {"odin"}, "odin": {"odinls-bin", "raylib"}, "odinls-bin": {"odin"}}
	if got := strings.Join(Cascade(f, []string{"raylib"}), " "); got != "odin odinls-bin" {
		t.Errorf("raylib: %s", got)
	}
	if got := Cascade(f, []string{"bat"}); len(got) != 0 {
		t.Errorf("bat: %v", got)
	}
}

func TestArchDependents(t *testing.T) {
	stubs(t, map[string]string{"pacman": `printf 'Name            : odin\nRequired By     : odinls-bin  raylib-extra\nOptional For    : None\n\nName            : raylib-extra\nRequired By     : None\n'`})
	got := For("arch", Env{}).(DependentsBackend).Dependents([]string{"odin", "raylib-extra"})
	if strings.Join(got, " ") != "odinls-bin" {
		t.Errorf("got %v", got)
	}
}

// Void's -X and OpenBSD's -qR print name-versions; xbps-remove and
// pkg_delete get every dependent with -C.
func TestRemoveCascade(t *testing.T) {
	stubs(t, map[string]string{
		"xbps-query": `case "$2" in odin) echo odinls-bin-0.1_2 ;; odinls-bin) ;; esac`,
		"pkg_info":   `case "$2" in odin) echo odinls-0.1p0 ;; esac`,
	})
	for sys, want := range map[string]string{
		"void":    "Dry run: xbps-remove -R odin odinls-bin\n",
		"openbsd": "Dry run: pkg_delete odin odinls\nDry run: pkg_delete -a\n",
	} {
		var out bytes.Buffer
		r := &system.Runner{DryRun: true, Err: &out, IsRoot: func() bool { return true }}
		if err := For(sys, Env{}).Remove(r, []string{"odin"}, true); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("%s:\n%s\nwant\n%s", sys, out.String(), want)
		}
	}
}

func TestVoidName(t *testing.T) {
	for pkgver, want := range map[string]string{
		"odinls-bin-0.1_2": "odinls-bin", "xorg-server-21.1.13_1": "xorg-server", "odinls-bin": "odinls-bin",
	} {
		if got := voidName(pkgver); got != want {
			t.Errorf("voidName(%s) = %s, want %s", pkgver, got, want)
		}
	}
}

// As dependencies, Debian and Fedora mark only the packages that were not
// installed before, as the other systems leave those as they were.
func TestInstallAsDeps(t *testing.T) {
	stubs(t, map[string]string{
		"dpkg-query": `printf 'installed\tbat\n'`,
		"rpm":        `printf 'bat\n'`,
	})
	for sys, want := range map[string]string{
		"debian": "Dry run: apt-get install bat delta\nDry run: apt-mark auto delta\n",
		"fedora": "Dry run: dnf install bat delta\nDry run: dnf mark dependency delta\n",
	} {
		var out bytes.Buffer
		r := &system.Runner{DryRun: true, Err: &out, IsRoot: func() bool { return true }}
		if err := For(sys, Env{}).Install(r, []string{"bat", "delta"}, InstallOptions{AsDeps: true}); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("%s:\n%s\nwant\n%s", sys, out.String(), want)
		}
	}
}
