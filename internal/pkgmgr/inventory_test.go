package pkgmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// inventory joins records as "name version repository size explicit
// description" lines, the fields separated by |.
func inventory(records Records) string {
	var out []string
	for _, record := range records {
		out = append(out, strings.Join(record, "|"))
	}
	return strings.Join(out, "\n")
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Arch reads pacman's local database; the repository is the sync
// database's, else aur when the AUR's dump has it, else local.
func TestArchInventory(t *testing.T) {
	db, cache := t.TempDir(), t.TempDir()
	saved := pacmanDB
	pacmanDB = db
	t.Cleanup(func() { pacmanDB = saved })
	desc := func(name, version, size, reason, text string) string {
		s := "%NAME%\n" + name + "\n\n%VERSION%\n" + version + "\n\n%DESC%\n" + text + "\n\n"
		if size != "" {
			s += "%SIZE%\n" + size + "\n\n"
		}
		if reason != "" {
			s += "%REASON%\n" + reason + "\n\n"
		}
		return s
	}
	writeFile(t, filepath.Join(db, "local", "bat-0.27.0-1", "desc"), desc("bat", "0.27.0-1", "7244413", "", "Cat clone"))
	writeFile(t, filepath.Join(db, "local", "glibc-2.40-1", "desc"), desc("glibc", "2.40-1", "48000000", "1", "C library"))
	writeFile(t, filepath.Join(db, "local", "foo-bin-1-1", "desc"), desc("foo-bin", "1-1", "100", "", "Foo"))
	writeFile(t, filepath.Join(db, "local", "mine-1-1", "desc"), desc("mine", "1-1", "", "", "Mine"))
	writeFile(t, filepath.Join(db, "local", "ALPM_DB_VERSION"), "9\n")
	writeFile(t, filepath.Join(cache, "popularity", "aur.tsv"), "foo-bin\t1\t0.1\n")
	stubs(t, map[string]string{"pacman": `[ "$1" = -Sl ] && printf 'core glibc 2.40-1 [installed]\nextra bat 0.27.0-1 [installed]\n'`})
	b := For("arch", Env{Cache: cache})

	records, err := b.Inventory(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `bat|0.27.0-1|extra|7244413|yes|Cat clone
foo-bin|1-1|aur|100|yes|Foo
glibc|2.40-1|core|48000000|no|C library
mine|1-1|local||yes|Mine`
	if got := inventory(records); got != want {
		t.Errorf("all:\n%s\nwant\n%s", got, want)
	}
	records, err = b.Inventory([]string{"glibc", "nope"})
	if got := inventory(records); got != "glibc|2.40-1|core|48000000|no|C library" || err == nil {
		t.Errorf("named: %s, %v", got, err)
	}
}

// Void reads the pkgdb plist; its _XBPS_ALTERNATIVES_ is no package, and a
// property's own dicts and arrays are skipped.
func TestReadPkgdb(t *testing.T) {
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple Computer//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>_XBPS_ALTERNATIVES_</key>
	<dict>
		<key>vi</key>
		<array><string>neovim</string></array>
	</dict>
	<key>bat</key>
	<dict>
		<key>installed_size</key>
		<integer>7244413</integer>
		<key>pkgver</key>
		<string>bat-0.24.0_1</string>
		<key>run_depends</key>
		<array><string>glibc>=2.39_1</string></array>
		<key>short_desc</key>
		<string>Cat(1) clone with wings</string>
	</dict>
	<key>glibc</key>
	<dict>
		<key>automatic-install</key>
		<true/>
		<key>alternatives</key>
		<dict><key>ld</key><array><string>x</string></array></dict>
		<key>installed_size</key>
		<integer>48000000</integer>
		<key>pkgver</key>
		<string>glibc-2.39_2</string>
		<key>short_desc</key>
		<string>GNU C library</string>
	</dict>
</dict>
</plist>
`
	records, err := readPkgdb(strings.NewReader(plist))
	if err != nil {
		t.Fatal(err)
	}
	want := `bat|0.24.0_1||7244413|yes|Cat(1) clone with wings
glibc|2.39_2||48000000|no|GNU C library`
	if got := inventory(records); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Debian's sizes are in KiB; packages only configured are left out.
func TestDebianInventory(t *testing.T) {
	stubs(t, map[string]string{
		"dpkg-query": `printf 'installed\tbat\t0.24.0-1\t7075\tcat with wings\nconfig-files\told\t1\t1\tGone\ninstalled\tlibc6\t2.36-9\t12000\tGNU C Library\n'`,
		"apt-mark":   `echo bat`,
	})
	records, err := For("debian", Env{}).Inventory(nil)
	want := `bat|0.24.0-1||7244800|yes|cat with wings
libc6|2.36-9||12288000|no|GNU C Library`
	if got := inventory(records); got != want || err != nil {
		t.Errorf("got\n%s\nwant\n%s\n%v", got, want, err)
	}
}

func TestFedoraInventory(t *testing.T) {
	stubs(t, map[string]string{
		"rpm": `printf 'bat\t0.24.0-3.fc41\t7244413\tcat with wings\nglibc\t2.40-1.fc41\t48000000\tGNU C library\n'`,
		"dnf": `echo bat`,
	})
	records, err := For("fedora", Env{}).Inventory([]string{"glibc", "bat"})
	want := `glibc|2.40-1.fc41||48000000|no|GNU C library
bat|0.24.0-3.fc41||7244413|yes|cat with wings`
	if got := inventory(records); got != want || err != nil {
		t.Errorf("got\n%s\nwant\n%s\n%v", got, want, err)
	}
}

// OpenBSD's pkg_info lists "name-version comment"; -mq the manual ones.
func TestOpenBSDInventory(t *testing.T) {
	stubs(t, map[string]string{
		"pkg_info": `if [ "$1" = -mq ]; then echo bash-5.2.37; else
printf 'bash-5.2.37         GNU Bourne Again Shell\nlibiconv-1.17       character set conversion library\n'; fi`,
	})
	records, err := For("openbsd", Env{}).Inventory(nil)
	want := `bash|5.2.37|||yes|GNU Bourne Again Shell
libiconv|1.17|||no|character set conversion library`
	if got := inventory(records); got != want || err != nil {
		t.Errorf("got\n%s\nwant\n%s\n%v", got, want, err)
	}
}

func TestDescFields(t *testing.T) {
	f := descFields([]byte("%NAME%\nbat\n\n%DEPENDS%\nglibc\ngcc-libs\n\n%REASON%\n1\n"))
	if f["NAME"] != "bat" || f["DEPENDS"] != "glibc" || f["REASON"] != "1" {
		t.Errorf("fields = %v", f)
	}
}

// Arch completes from the AUR's dump and pacman -Slq, without a snapshot:
// only the names with the prefix, sorted, each once.
func TestArchAvailableWith(t *testing.T) {
	cache := t.TempDir()
	writeFile(t, filepath.Join(cache, "popularity", "aur.tsv"), "kitty-git\t5\t0.1\nyay\t1\t0.1\nkitty\t1\t0\n")
	stubs(t, map[string]string{"pacman": `[ "$1" = -Slq ] && printf 'kitty\nkitty-terminfo\nbat\n'`})
	b := For("arch", Env{Cache: cache}).(*arch)
	if got := strings.Join(b.AvailableWith("kit"), " "); got != "kitty kitty-git kitty-terminfo" {
		t.Errorf("kit: %s", got)
	}
	if got := len(b.Available()); got != 5 {
		t.Errorf("all: %d names", got)
	}
}

// A stale list that cannot be made again here is kept, rather than made at
// every completion.
func TestCachedNamesStale(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "names", "test")
	writeFile(t, file, "old\n")
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(file, old, old)
	made := false
	list := func() []string { made = true; return []string{"new"} }
	// Writable: made again.
	if got := cachedNames(root, "test", list); strings.Join(got, " ") != "new" || !made {
		t.Errorf("writable: %v, made %v", got, made)
	}
	os.Chtimes(file, old, old)
	os.Chmod(filepath.Join(root, "names"), 0o555)
	t.Cleanup(func() { os.Chmod(filepath.Join(root, "names"), 0o755) })
	made = false
	if got := cachedNames(root, "test", list); strings.Join(got, " ") != "new" || made {
		t.Errorf("not writable: %v, made %v", got, made)
	}
}
