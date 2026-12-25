package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	catalog := filepath.Join(dir, "catalog")
	os.MkdirAll(filepath.Join(dir, "upkg"), 0o755)
	os.Mkdir(catalog, 0o755)
	os.WriteFile(filepath.Join(catalog, "only-in-config.toml"), []byte("name = \"Test\"\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "upkg", "config"),
		[]byte("# a comment\nUPKG_INDEX=\""+catalog+"\"\n"), 0o644)
	env := []string{"XDG_CONFIG_HOME=" + dir, "UPKG_SYSTEM=debian"}

	out, err := upkgIn(t, env, "index", "ids")
	if err != nil || out != "only-in-config\n" {
		t.Errorf("from the config file: %q, %v", out, err)
	}
	fixture, _ := filepath.Abs("testdata/packages")
	out, err = upkgIn(t, append(env, "UPKG_INDEX="+fixture), "index", "ids", "delta")
	if err != nil || out != "delta\n" {
		t.Errorf("from the environment: %q, %v", out, err)
	}
}

// index sync puts a tarball's packages/ in the cache, offline: on Void,
// whose package manager is a stub here, without lookups, and with fresh
// popularity sources, which it does not download again: the AUR's dump
// too, recent and with its descriptions.
func TestSyncFromTarball(t *testing.T) {
	dir := t.TempDir()
	fixture, _ := filepath.Abs("testdata/packages")
	tarball := filepath.Join(dir, "main.tar.gz")
	writeTarball(t, tarball, "upkg-main/packages", fixture)
	root := filepath.Join(dir, "cache")
	// An older version's place for them, which the sync moves.
	os.MkdirAll(filepath.Join(root, "popularity"), 0o755)
	os.WriteFile(filepath.Join(root, "popularity", "pkgstats.tsv"), []byte("ripgrep\t79.79\n"), 0o644)
	os.WriteFile(filepath.Join(root, "popularity", "popcon.tsv"), []byte("\t2\nripgrep\t1\t1\n"), 0o644)
	os.WriteFile(filepath.Join(root, "popularity", "aur.tsv"),
		[]byte("yay-bin\t372\t2.559136\t13.1.0-1\t\thttps://github.com/Jguer/yay\tAn AUR helper\n"), 0o644)
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	os.WriteFile(filepath.Join(stubs, "xbps-query"), []byte("#!/bin/sh\nexit 1\n"), 0o755)

	cmd := exec.Command(buildUpkg(t), "index", "sync", "-l")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"UPKG_SYSTEM=void", "UPKG_REPOLOGY=off", "UPKG_CACHE=" + root,
		"UPKG_SYNC_URL=file://" + tarball}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("index sync: %v\n%s", err, out)
	}
	want, _ := os.ReadDir(fixture)
	for _, e := range want {
		got, err := os.ReadFile(filepath.Join(root, "sources", "packages", e.Name()))
		expected, _ := os.ReadFile(filepath.Join(fixture, e.Name()))
		if err != nil || string(got) != string(expected) {
			t.Errorf("%s: not synced as it was (%v)", e.Name(), err)
		}
		if info, err := os.Stat(filepath.Join(root, "sources", "packages", e.Name())); err == nil &&
			info.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode %v, not readable by everyone", e.Name(), info.Mode().Perm())
		}
	}
	if state, _ := os.ReadFile(filepath.Join(root, "sources", "packages", ".sync")); !strings.HasPrefix(string(state), "file://"+tarball+"\t") {
		t.Errorf("sources/packages/.sync = %q", state)
	}
	if _, err := os.Stat(filepath.Join(root, "sources", "popularity", "aur.tsv")); err != nil {
		t.Errorf("the popularity was not moved: %v", err)
	}
	// Nothing but what the cache keeps.
	var kept []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		kept = append(kept, e.Name())
	}
	if strings.Join(kept, " ") != "sources" {
		t.Errorf("the cache has: %v", kept)
	}
}

// writeTarball writes a gzipped tarball with a directory's files under a
// path.
func writeTarball(t *testing.T, file, under, dir string) {
	t.Helper()
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		tw.WriteHeader(&tar.Header{Name: under + "/" + e.Name(), Mode: 0o644, Size: int64(len(data)),
			Typeflag: tar.TypeReg})
		tw.Write(data)
	}
	tw.Close()
	gz.Close()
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
	fixture, _ := filepath.Abs("testdata/packages")
	run := func(args ...string) string {
		cmd := exec.Command(buildUpkg(t), args...)
		cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
			"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
			"UPKG_INDEX=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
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
	fixture, _ := filepath.Abs("testdata/packages")
	cmd := exec.Command(buildUpkg(t), "rm", "odin")
	cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
		"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
		"UPKG_INDEX=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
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
	fixture, _ := filepath.Abs("testdata/packages")
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command(buildUpkg(t), args...)
		cmd.Env = []string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C", "HOME=" + dir,
			"XDG_CONFIG_HOME=" + dir, "UPKG_CACHE=" + filepath.Join(dir, "cache"),
			"UPKG_INDEX=" + fixture, "UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off"}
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
		"lists/base":    "git\nzsh\ntmux\ndelta\nnope\n",
		"packages.map":  "# my names\ndelta repology=git-delta arch=git-delta debian=git-delta void=delta\n",
	}
	for name, text := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(lists, name)), 0o755)
		os.WriteFile(filepath.Join(lists, name), []byte(text), 0o644)
	}
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	for name, script := range map[string]string{
		// zsh installed as a dependency, git and htop by name.
		"dpkg-query": `printf 'installed\tzsh\t5.9\t2500\tshell\ninstalled\tgit\t2.47\t40000\tvcs\ninstalled\thtop\t3.4\t300\ttop\n'`,
		"apt-mark":   `echo git; echo htop`,
		"apt-cache":  `case "$3" in git|zsh|tmux|git-delta) exit 0 ;; esac; exit 100`,
		"apt-get":    `printf 'Inst git-delta (0.18 Debian:13/stable [amd64])\n'`,
		"sudo":       `exit 1`,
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
	want := "install\tgit-delta\nmark\tzsh\ndrift\thtop\nunknown\tnope\n"
	if stdout.String() != want {
		t.Errorf("plan:\n%s\nwant\n%s\nstderr:\n%s", stdout.String(), want, stderr.String())
	}
	for _, line := range []string{"Dry run: sudo apt-get -y install git-delta", "Dry run: sudo apt-mark manual zsh"} {
		if !strings.Contains(stderr.String(), line) {
			t.Errorf("missing %q in:\n%s", line, stderr.String())
		}
	}
	// git and zsh gained lines; delta kept its own; the header stayed.
	data, _ := os.ReadFile(filepath.Join(lists, "packages.map"))
	wantMap := "# my names\ndelta repology=git-delta arch=git-delta void=delta debian=git-delta\ngit debian=git\nzsh debian=zsh\n"
	if string(data) != wantMap {
		t.Errorf("packages.map:\n%s\nwant\n%s", data, wantMap)
	}
}
