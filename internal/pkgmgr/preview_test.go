package pkgmgr

import "testing"

// Arch's preview is pacman -Sp's packages, with -Si's sizes and
// descriptions; without a snapshot, -Si answers.
func TestArchPreview(t *testing.T) {
	stubs(t, map[string]string{"pacman": `case "$1" in
-Sp) printf 'librsync\t1:2.3.4-2\textra\nkitty\t0.51.1-1\textra\n' ;;
-Si) printf 'Repository      : extra\nName            : kitty\nVersion         : 0.51.1-1\nDescription     : A terminal\nInstalled Size  : 81.93 MiB\n\nRepository      : extra\nName            : librsync\nVersion         : 1:2.3.4-2\nDescription     : Deltas\nInstalled Size  : 101.00 KiB\n\n' ;;
esac`})
	records, err := For("arch", Env{Cache: t.TempDir()}).Preview([]string{"kitty"}, InstallOptions{})
	want := "librsync|1:2.3.4-2|extra|0.10 MiB|Deltas\nkitty|0.51.1-1|extra|81.93 MiB|A terminal"
	if got := inventory(records); got != want || err != nil {
		t.Errorf("got\n%s\nwant\n%s\n%v", got, want, err)
	}
}

func TestParseXbpsDryRun(t *testing.T) {
	out := `libxkbcommon-1.7.0_1 install x86_64 https://repo-default.voidlinux.org/current 912345 300000
kitty-0.36.4_1 install x86_64 https://repo-default.voidlinux.org/current 85912345 20000000
old-1.0_1 remove x86_64 https://repo-default.voidlinux.org/current 100 0
`
	want := "libxkbcommon|1.7.0_1||912345\nkitty|0.36.4_1||85912345"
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
