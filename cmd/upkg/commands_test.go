package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sobh/upkg/internal/index"
)

// upkgIn runs upkg with only the environment given, and returns its stdout.
func upkgIn(t *testing.T, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(buildUpkg(t), args...)
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "LC_ALL=C"}, env...)
	out, err := cmd.Output()
	return string(out), err
}

// A config file sets what the environment does not.
func TestConfigFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "upkg"), 0o755)
	os.WriteFile(filepath.Join(dir, "upkg", "config"),
		[]byte("# a comment\nUPKG_HOST=\"from-config\"\n"), 0o644)
	env := []string{"XDG_CONFIG_HOME=" + dir, "UPKG_SYSTEM=debian", "UPKG_CACHE=" + filepath.Join(dir, "cache")}
	out, err := upkgIn(t, env, "-o", "text", "-c", "host", "index")
	if err != nil || out != "from-config\n" {
		t.Errorf("from the config file: %q, %v", out, err)
	}
	out, err = upkgIn(t, append(env, "UPKG_HOST=from-env"), "-o", "text", "-c", "host", "index")
	if err != nil || out != "from-env\n" {
		t.Errorf("from the environment: %q, %v", out, err)
	}
}

// index sync builds the index from fresh popularity tables, which it does
// not download again, offline: on Void, whose package manager is a stub
// here, it moves an older version's popularity/ into sources/, and keeps
// nothing else.
func TestIndexSync(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "cache")
	os.MkdirAll(filepath.Join(root, "popularity"), 0o755)
	os.WriteFile(filepath.Join(root, "popularity", "pkgstats.tsv"), []byte("ripgrep\t79.79\n"), 0o644)
	os.WriteFile(filepath.Join(root, "popularity", "popcon.tsv"), []byte("\t2\nripgrep\t1\t1\n"), 0o644)
	os.WriteFile(filepath.Join(root, "popularity", "aur.tsv"),
		[]byte("yay-bin\t372\t2.559136\t13.1.0-1\t\thttps://github.com/Jguer/yay\tAn AUR helper\n"), 0o644)
	os.MkdirAll(filepath.Join(root, "catalog"), 0o755)
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	os.WriteFile(filepath.Join(stubs, "xbps-query"), []byte("#!/bin/sh\nexit 1\n"), 0o755)

	cmd := exec.Command(buildUpkg(t), "index", "sync")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"UPKG_SYSTEM=void", "UPKG_REPOLOGY=off", "UPKG_CACHE=" + root}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("index sync: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "sources", "popularity", "aur.tsv")); err != nil {
		t.Errorf("the popularity was not moved: %v", err)
	}
	var kept []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		kept = append(kept, e.Name())
	}
	if strings.Join(kept, " ") != "sources" {
		t.Errorf("the cache has: %v", kept)
	}
}

// A dry run of add names the packages installed already, and then those it
// would install; not with -f, which reinstalls them.
func TestDryRunInstalled(t *testing.T) {
	dir := t.TempDir()
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	// No preview: -Sp fails, so add asks as pacman does.
	os.WriteFile(filepath.Join(stubs, "pacman"), []byte("#!/bin/sh\n[ \"$1\" = -Qq ] && echo bat\n[ \"$1\" = -Sp ] && exit 1\nexit 0\n"), 0o755)
	os.WriteFile(filepath.Join(stubs, "sudo"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	fixture, _ := filepath.Abs("testdata/lists")
	run := func(args ...string) string {
		cmd := exec.Command(buildUpkg(t), args...)
		cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
			"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
			"UPKG_LISTS=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	want := "Dry run: sudo pacman -S --needed bat git-delta\n" +
		"upkg: Installed already, 1 of 2: bat\nupkg: To install, 1 of 2: git-delta\n"
	if got := run("-n", "add", "bat", "delta"); got != want {
		t.Errorf("add:\n%s\nwant\n%s", got, want)
	}
	if got := run("-n", "add", "-f", "bat"); got != "Dry run: sudo pacman -S bat\n" {
		t.Errorf("add -f:\n%s", got)
	}
}

// A removal that fails names the packages that depend on those removed,
// and how to remove them too.
func TestRemoveDependents(t *testing.T) {
	dir := t.TempDir()
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	os.WriteFile(filepath.Join(stubs, "sudo"), []byte("#!/bin/sh\nexec \"$@\"\n"), 0o755)
	os.WriteFile(filepath.Join(stubs, "pacman"), []byte(`#!/bin/sh
case "$1" in
-Rsn) echo "error: failed to prepare transaction" >&2; exit 1 ;;
-Qi) printf 'Name            : odin\nRequired By     : odinls-bin\n' ;;
-Si|-Q) exit 0 ;;
esac
exit 1
`), 0o755)
	fixture, _ := filepath.Abs("testdata/lists")
	cmd := exec.Command(buildUpkg(t), "rm", "odin")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
		"UPKG_LISTS=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("succeeded:\n%s", out)
	}
	want := "upkg: error: Installed packages depend on odin: odinls-bin. " +
		"Remove them too with upkg rm odin odinls-bin, or upkg rm -C odin.\n"
	if !strings.HasSuffix(string(out), want) {
		t.Errorf("output:\n%s\nwant it to end with\n%s", out, want)
	}
}

// add prints what it would install, dependencies included, and asks: no
// installs nothing; yes runs pacman once, which does not ask again.
func TestInstallPreview(t *testing.T) {
	dir := t.TempDir()
	stubs := filepath.Join(dir, "bin")
	log := filepath.Join(dir, "log")
	os.Mkdir(stubs, 0o755)
	os.WriteFile(filepath.Join(stubs, "sudo"), []byte("#!/bin/sh\nexec \"$@\"\n"), 0o755)
	os.WriteFile(filepath.Join(stubs, "pacman"), []byte(`#!/bin/sh
case "$1" in
-Qq) echo bat ;;
-Sl) ;;
-Sp) for last; do :; done
	if [ "$last" = kitty ]; then printf 'librsync\t1:2.3.4-2\textra\t\t39403\nkitty\t0.51.1-1\textra\t\t20647378\n'; fi ;;
-Si) printf 'Repository      : extra\nName            : kitty\nVersion         : 0.51.1-1\nDescription     : A terminal\nInstalled Size  : 81.93 MiB\n\nRepository      : extra\nName            : librsync\nVersion         : 1:2.3.4-2\nDescription     : Deltas\nInstalled Size  : 101.00 KiB\n\n' ;;
*) echo "$@" >>`+log+` ;;
esac
`), 0o755)
	fixture, _ := filepath.Abs("testdata/lists")
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command(buildUpkg(t), args...)
		cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
			"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
			"UPKG_LISTS=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run("n\n", "add", "kitty")
	if err == nil || !strings.Contains(out, "kitty\t0.51.1-1\textra\t85909832\tyes\tA terminal") ||
		!strings.Contains(out, "librsync\t1:2.3.4-2\textra\t103424\tno\tDeltas") ||
		!strings.Contains(out, "Proceed with installation? [Y/n]") || strings.Contains(out, "error") ||
		!strings.Contains(out, "upkg: Download 19.73 MiB, installed 82.03 MiB") {
		t.Errorf("no: %v\n%s", err, out)
	}
	if data, _ := os.ReadFile(log); len(data) > 0 {
		t.Errorf("no installed: %s", data)
	}
	if out, err := run("y\n", "add", "kitty"); err != nil {
		t.Errorf("yes: %v\n%s", err, out)
	}
	if data, _ := os.ReadFile(log); string(data) != "--noconfirm -S --needed kitty\n" {
		t.Errorf("yes ran: %q", data)
	}
	if out, _ := run("", "add", "bat"); !strings.Contains(out, "Nothing to install") {
		t.Errorf("installed already:\n%s", out)
	}
}

// apply installs what this host's lists declare and is missing, marks the
// declared dependencies explicit, reports drift, lists names that do not
// resolve with exit code 3, and adds the names packages.map lacks; on
// Debian, whose tools are stubs here, offline.
func TestApply(t *testing.T) {
	dir := t.TempDir()
	lists := filepath.Join(dir, "upkg")
	files := map[string]string{
		"hosts/default": "@base\n-tmux\n",
		"lists/base":    "git\nzsh\ntmux\ndelta\nnope\n~fonts-noto\n~htop\n",
		"packages.map":  "# my names\ndelta repology=git-delta arch=git-delta debian=git-delta void=delta\n",
	}
	for name, text := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(lists, name)), 0o755)
		os.WriteFile(filepath.Join(lists, name), []byte(text), 0o644)
	}
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	for name, script := range map[string]string{
		// zsh installed as a dependency; git, htop, and vim by name.
		"dpkg-query": `printf 'installed\tzsh\t5.9\t2500\tshell\ninstalled\tgit\t2.47\t40000\tvcs\ninstalled\thtop\t3.4\t300\ttop\ninstalled\tvim\t9.1\t3000\teditor\n'`,
		"apt-mark":   `echo git; echo htop; echo vim`,
		"apt-cache":  `case "$3" in git|zsh|tmux|git-delta|fonts-noto|htop) exit 0 ;; esac; exit 100`,
		// What installing git-delta pulls in counts, but is not listed.
		"apt-get": `case "$*" in *fonts-noto*) printf 'Inst fonts-noto (1 Debian:13/stable [all])\n' ;;
*) printf 'Inst libgit2 (1.9 Debian:13/stable [amd64])\nInst git-delta (0.18 Debian:13/stable [amd64])\n' ;; esac`,
		"sudo": `exit 1`,
	} {
		os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755)
	}
	cmd := exec.Command(buildUpkg(t), "-n", "-o", "text", "-c", "action,name", "apply")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"UPKG_SYSTEM=debian", "UPKG_REPOLOGY=off", "UPKG_LISTS=" + lists, "UPKG_CACHE=" + filepath.Join(dir, "cache")}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != exitPartial {
		t.Errorf("exit %d (%v); want %d\n%s", code, err, exitPartial, stderr.String())
	}
	want := "install\tgit-delta\ninstall-dep\tfonts-noto\nmark\tzsh\nmark-dep\thtop\ndrift\tvim\nunknown\tnope\n"
	if stdout.String() != want {
		t.Errorf("plan:\n%s\nwant\n%s\nstderr:\n%s", stdout.String(), want, stderr.String())
	}
	for _, line := range []string{"Dry run: sudo apt-get -y install git-delta", "Dry run: sudo apt-mark manual zsh",
		"Dry run: sudo apt-get -y install fonts-noto", "Dry run: sudo apt-mark auto fonts-noto",
		"Dry run: sudo apt-mark auto htop", "1 dependency pulled in"} {
		if !strings.Contains(stderr.String(), line) {
			t.Errorf("missing %q in:\n%s", line, stderr.String())
		}
	}
	// git and zsh gained lines; delta kept its own; the header stayed.
	data, _ := os.ReadFile(filepath.Join(lists, "packages.map"))
	wantMap := "# my names\ndelta repology=git-delta arch=git-delta void=delta debian=git-delta\nfonts-noto debian=fonts-noto\ngit debian=git\nhtop debian=htop\nzsh debian=zsh\n"
	if string(data) != wantMap {
		t.Errorf("packages.map:\n%s\nwant\n%s", data, wantMap)
	}
}

// A name with a packages.map line is what the line says: delta is Arch's
// git-delta, never also the AUR's unrelated delta.
func TestMapLineDecides(t *testing.T) {
	dir := t.TempDir()
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	// Arch has no package named delta; the AUR, in the index, has one.
	os.WriteFile(filepath.Join(stubs, "pacman"), []byte("#!/bin/sh\n[ \"$1\" = -Sp ] && exit 1\n[ \"$3\" = delta ] && exit 1\nexit 0\n"), 0o755)
	os.WriteFile(filepath.Join(stubs, "sudo"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	cache := filepath.Join(dir, "cache")
	os.MkdirAll(cache, 0o755)
	row := make([]string, index.Fields)
	row[index.Name], row[index.Version], row[index.Repository] = "delta", "1-1", "aur"
	if err := index.Write(cache, [][]string{row}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	fixture, _ := filepath.Abs("testdata/lists")
	cmd := exec.Command(buildUpkg(t), "-n", "add", "delta")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + cache,
		"UPKG_LISTS=" + fixture, "UPKG_SYSTEM=arch"}
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "pacman -S --needed git-delta") || strings.Contains(string(out), "yay") {
		t.Errorf("add delta:\n%s", out)
	}
}

// add -H and -l declare what they install, ~ with -d; rm --forget takes
// it out of every file; apply --adopt declares the drift, with
// packages.map lines from what is installed: on Debian, its tools stubs.
func TestDeclare(t *testing.T) {
	dir := t.TempDir()
	lists := filepath.Join(dir, "upkg")
	for name, text := range map[string]string{
		"hosts/default": "@base\n",
		"lists/base":    "# base\ngit\n",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(lists, name)), 0o755)
		os.WriteFile(filepath.Join(lists, name), []byte(text), 0o644)
	}
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	for name, script := range map[string]string{
		"dpkg-query": `printf 'installed\tgit\t2.47\t40000\tvcs\ninstalled\thtop\t3.4\t300\ttop\ninstalled\tvim\t9.1\t3000\teditor\n'`,
		"apt-mark":   `echo git; echo htop; echo vim`,
		"apt-cache":  `exit 0`,
		"apt-get":    `exit 0`,
		"sudo":       `exec "$@"`,
	} {
		os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755)
	}
	run := func(args ...string) string {
		cmd := exec.Command(buildUpkg(t), append([]string{"-y"}, args...)...)
		cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
			"UPKG_SYSTEM=debian", "UPKG_REPOLOGY=off", "UPKG_LISTS=" + lists, "UPKG_HOST=box",
			"UPKG_CACHE=" + filepath.Join(dir, "cache")}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("upkg %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(lists, name))
		return string(data)
	}
	run("add", "-H", "htop")
	if got := read("hosts/box"); got != "@base\nhtop\n" {
		t.Errorf("hosts/box, from the default: %q", got)
	}
	run("add", "-l", "base", "-d", "fonts-noto")
	if got := read("lists/base"); got != "# base\ngit\n~fonts-noto\n" {
		t.Errorf("lists/base: %q", got)
	}
	run("rm", "--forget", "htop")
	if got := read("hosts/box"); got != "@base\n" {
		t.Errorf("forgotten: %q", got)
	}
	out := run("apply", "--adopt", "-l", "extra")
	if got := read("lists/extra"); got != "htop\nvim\n" {
		t.Errorf("adopted: %q", got)
	}
	if !strings.Contains(out, "is not in") {
		t.Errorf("no hint that lists/extra is not included:\n%s", out)
	}
	if got := read("packages.map"); !strings.Contains(got, "htop debian=htop\n") || !strings.Contains(got, "vim debian=vim\n") {
		t.Errorf("packages.map:\n%s", got)
	}
}
