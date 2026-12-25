package pkgmgr

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/system"
)

// Arch's preview is pacman -Sp's packages, with -Si's sizes and
// descriptions; without a snapshot, -Si answers.
func TestArchPreview(t *testing.T) {
	stubs(t, map[string]string{"pacman": `case "$1" in
-Sp) printf 'librsync\t1:2.3.4-2\textra\t\t39403\nkitty\t0.51.1-1\textra\t\t20647378\n' ;;
-Si) printf 'Repository      : extra\nName            : kitty\nVersion         : 0.51.1-1\nDescription     : A terminal\nInstalled Size  : 81.93 MiB\n\nRepository      : extra\nName            : librsync\nVersion         : 1:2.3.4-2\nDescription     : Deltas\nInstalled Size  : 101.00 KiB\n\n' ;;
esac`})
	records, err := For("arch", Env{Cache: t.TempDir()}).Preview([]string{"kitty"}, InstallOptions{})
	want := "librsync|1:2.3.4-2|extra|103424|Deltas|39403\nkitty|0.51.1-1|extra|85909832|A terminal|20647378"
	if got := inventory(records); got != want || err != nil {
		t.Errorf("got\n%s\nwant\n%s\n%v", got, want, err)
	}
}

func TestParseXbpsDryRun(t *testing.T) {
	out := `libxkbcommon-1.7.0_1 install x86_64 https://repo-default.voidlinux.org/current 912345 300000
kitty-0.36.4_1 install x86_64 https://repo-default.voidlinux.org/current 85912345 20000000
old-1.0_1 remove x86_64 https://repo-default.voidlinux.org/current 100 0
`
	want := "libxkbcommon|1.7.0_1||912345|300000\nkitty|0.36.4_1||85912345|20000000"
	if got := inventory(parseXbpsDryRun(out)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseAptSimulation(t *testing.T) {
	out := `NOTE: This is only a simulation!
Reading package lists...
The following NEW packages will be installed:
  kitty kitty-terminfo
Inst kitty-terminfo (0.26.5-5 Debian:12.5/stable [all])
Inst libc6 [2.36-9] (2.36-9+deb12u4 Debian:12.5/stable [amd64])
Inst kitty (0.26.5-5 Debian:12.5/stable [amd64])
Conf kitty-terminfo (0.26.5-5 Debian:12.5/stable [all])
`
	want := "kitty-terminfo|0.26.5-5\nlibc6|2.36-9+deb12u4\nkitty|0.26.5-5"
	if got := inventory(parseAptSimulation(out)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// dnf5 and dnf4 print their transaction tables alike enough.
func TestParseDnfTransaction(t *testing.T) {
	dnf5 := `Updating and loading repositories:
Repositories loaded.
Package                     Arch    Version              Repository      Size
Installing:
 kitty                      x86_64  0.36.4-1.fc41        updates     12.3 MiB
Installing dependencies:
 kitty-terminfo             noarch  0.36.4-1.fc41        updates    138.4 KiB
Upgrading:
 glibc                      x86_64  2.40-9.fc41          updates      6.6 MiB
   replacing glibc          x86_64  2.40-3.fc41          updates      6.6 MiB

Transaction Summary:
 Installing:         2 packages
Operation aborted by the user.
`
	want := "kitty|0.36.4-1.fc41\nkitty-terminfo|0.36.4-1.fc41\nglibc|2.40-9.fc41"
	if got := inventory(parseDnfTransaction(dnf5)); got != want {
		t.Errorf("dnf5 got\n%s\nwant\n%s", got, want)
	}
}

func TestParsePkgAddDryRun(t *testing.T) {
	out := `quirks-7.14 signed on 2026-12-20T10:01:02Z
kitty-0.36.4:libiconv-1.17: ok
kitty-0.36.4:gettext-runtime-0.22.5: ok
kitty-0.36.4: ok
`
	want := "libiconv|1.17\ngettext-runtime|0.22.5\nkitty|0.36.4"
	if got := inventory(parsePkgAddDryRun(out)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// dnf without a table previews nothing to install only when it says so.
func TestFedoraPreviewFails(t *testing.T) {
	stubs(t, map[string]string{"dnf": `echo "Error: no such command" >&2; exit 2`})
	if _, err := For("fedora", Env{}).Preview([]string{"bat"}, InstallOptions{}); err == nil {
		t.Error("a failed dnf previewed")
	}
	stubs(t, map[string]string{"dnf": `echo "Nothing to do."`})
	if rows, err := For("fedora", Env{}).Preview([]string{"bat"}, InstallOptions{}); err != nil || len(rows) != 0 {
		t.Errorf("nothing to do: %v, %v", rows, err)
	}
}

func TestRemovedParsers(t *testing.T) {
	xbps := "odinls-bin-0.1_2 remove x86_64 https://repo 100\nodin-2026.10_1 remove x86_64 https://repo 200\n"
	if got := strings.Join(xbpsRemoved(xbps), " "); got != "odinls-bin odin" {
		t.Errorf("xbps: %s", got)
	}
	apt := "Remv odinls [0.1]\nRemv odin [2026.10]\nConf x (1)\n"
	if got := strings.Join(aptRemoved(apt), " "); got != "odinls odin" {
		t.Errorf("apt: %s", got)
	}
	dnf := `Package   Arch    Version   Repository   Size
Removing:
 odin     x86_64  2026.10   @System      1 MiB
Removing dependent packages:
 odinls   x86_64  0.1       @System      1 KiB
Removing unused dependencies:
 raylib   x86_64  5.0       @System      1 MiB

Transaction Summary:
`
	if got := strings.Join(dnfNames(parseDnfSections(dnf, "Removing")), " "); got != "odin odinls raylib" {
		t.Errorf("dnf: %s", got)
	}
}

// Arch previews a removal with pacman -Rsp, as installed; a removal pacman
// refuses has no preview.
func TestArchPreviewRemove(t *testing.T) {
	db := t.TempDir()
	saved := pacmanDB
	pacmanDB = db
	t.Cleanup(func() { pacmanDB = saved })
	writeFile(t, filepath.Join(db, "local", "odin-1-1", "desc"), "%NAME%\nodin\n\n%VERSION%\n1-1\n\n%SIZE%\n2048\n\n%DESC%\nOdin\n")
	writeFile(t, filepath.Join(db, "local", "raylib-5-1", "desc"), "%NAME%\nraylib\n\n%VERSION%\n5-1\n\n%REASON%\n1\n\n%DESC%\nGames\n")
	stubs(t, map[string]string{"pacman": `case "$1" in
-Rsp) printf 'raylib\nodin\n' ;;
-Rscp) printf 'odin\n' ;;
-Sl) ;;
*) exit 1 ;;
esac`})
	b := For("arch", Env{Cache: t.TempDir()})
	records, err := b.PreviewRemove([]string{"odin"}, false)
	if got := inventory(records); got != "odin|1-1|local|2048|yes|Odin\nraylib|5-1|local||no|Games" || err != nil {
		t.Errorf("got\n%s\n%v", got, err)
	}
	stubs(t, map[string]string{"pacman": "exit 1"})
	if _, err := b.PreviewRemove([]string{"odin"}, false); err == nil {
		t.Error("a refused removal previewed")
	}
}

// checkupdates exits 2 when nothing is out of date: no upgrade, no error.
func TestArchPreviewUpgradeNone(t *testing.T) {
	stubs(t, map[string]string{"checkupdates": "exit 2", "pacman": "exit 0"})
	records, err := For("arch", Env{Cache: t.TempDir()}).PreviewUpgrade(&system.Runner{DryRun: true}, UpgradeOptions{Repos: true, Builds: true})
	if len(records) != 0 || err != nil {
		t.Errorf("%v, %v", records, err)
	}
}

// Confirmed, the package managers do not ask again; on Arch, the helper,
// which builds, still does; Debian syncs once.
func TestUpgradeConfirmed(t *testing.T) {
	lookPath := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	for sys, want := range map[string]string{
		"arch":    "Dry run: pacman --noconfirm -Syu\nDry run: yay -Sua --devel\n",
		"void":    "Dry run: xbps-install -y -Su\n",
		"fedora":  "Dry run: dnf -y upgrade --refresh\n",
		"openbsd": "Dry run: pkg_add -I -u\n",
	} {
		var out bytes.Buffer
		r := &system.Runner{DryRun: true, Err: &out, IsRoot: func() bool { return true }}
		b := For(sys, Env{LookPath: lookPath, Settings: map[string]string{"UPKG_AUR_HELPER": "yay"}})
		if err := b.Upgrade(r, UpgradeOptions{Confirmed: true, Repos: true, Builds: true}); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("%s:\n%s\nwant\n%s", sys, out.String(), want)
		}
	}
	// repos is pacman alone, asking unless confirmed; builds the helper
	// alone, which asks itself.
	for _, test := range []struct {
		o    UpgradeOptions
		want string
	}{
		{UpgradeOptions{Confirmed: true, Repos: true}, "Dry run: pacman --noconfirm -Syu\n"},
		{UpgradeOptions{Repos: true}, "Dry run: pacman -Syu\n"},
		{UpgradeOptions{Builds: true}, "Dry run: yay -Sua --devel\n"},
		{UpgradeOptions{Repos: true, Builds: true}, "Dry run: yay -Syu --devel\n"},
	} {
		var out bytes.Buffer
		r := &system.Runner{DryRun: true, Err: &out, IsRoot: func() bool { return true }}
		b := For("arch", Env{LookPath: lookPath, Settings: map[string]string{"UPKG_AUR_HELPER": "yay"}})
		if err := b.Upgrade(r, test.o); err != nil || out.String() != test.want {
			t.Errorf("%+v: %q, %v", test.o, out.String(), err)
		}
	}
	stubs(t, map[string]string{"apt-get": "exit 1"})
	var out bytes.Buffer
	r := &system.Runner{DryRun: true, Err: &out, IsRoot: func() bool { return true }}
	b := For("debian", Env{})
	b.PreviewUpgrade(r, UpgradeOptions{Repos: true})
	b.Upgrade(r, UpgradeOptions{Repos: true})
	if want := "Dry run: apt-get update\nDry run: apt-get upgrade\n"; out.String() != want {
		t.Errorf("debian:\n%s\nwant\n%s", out.String(), want)
	}
}

// checkupdates' database gives the upgrades, and pacman -Sup the new
// dependencies they pull in, a dependency's row.
func TestCheckupRows(t *testing.T) {
	t.Setenv("CHECKUPDATES_DB", t.TempDir())
	stubs(t, map[string]string{"pacman": `case "$*" in
*-Sup*) printf 'librice\t0.4.3-1\textra\t1000\ngst\t1.28-2\textra\t2000\n' ;;
*-Si*librice*) printf 'Repository      : extra\nName            : librice\nInstalled Size  : 3.00 MiB\nDescription     : ICE\n\n' ;;
*-Si*) printf 'Repository      : extra\nName            : gst\nDownload Size   : 1.95 KiB\nInstalled Size  : 10.00 MiB\nDescription     : Media\n\n' ;;
esac`})
	rows, ok := For("arch", Env{}).(*arch).checkupRows(Records{{"gst", "1.28-2"}})
	want := "librice|0.4.3-1|extra|3145728|no|ICE|1000\ngst|1.28-2|extra|10485760||Media|2000"
	if got := inventory(rows); got != want || !ok {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
