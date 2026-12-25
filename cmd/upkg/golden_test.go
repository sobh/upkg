package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// rewrite rewrites the golden files: go test ./cmd/upkg -update
var rewrite = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// goldenCase runs upkg with args and env, the assignments on top of the
// test's own, and compares its exit code, stdout, and stderr with
// testdata/golden/NAME.
type goldenCase struct {
	name string
	env  []string
	args []string
}

func c(name string, env string, args ...string) goldenCase {
	return goldenCase{name, strings.Fields(env), args}
}

// The cases need nothing of the machine they run on: fixture lists and a
// packages.map, no config, no cache, Repology off, and on PATH only stubs of
// sudo and the package managers, which fail. TMP in a case's environment
// is the test's directory, which has an empty cache of the user's,
// own-cache.
var goldenCases = []goldenCase{
	// Options, dispatch, and help.
	c("help-flag", "", "-h"),
	c("no-arguments", ""),
	c("unknown-option", "", "-x"),
	c("combined-options", "", "-nx"),
	c("unknown-format", "", "-o", "yaml", "find", "x"),
	c("output-without-value", "", "-o"),
	c("columns-without-value", "", "-c"),
	c("unknown-command", "", "frobnicate"),
	c("misspelled-command", "", "instal", "bat"),
	c("help-command", "", "help"),
	c("help-add", "", "help", "add"),
	c("help-index", "", "index", "-h"),
	c("config", "UPKG_HOST=hera UPKG_TABLE=plain", "config"),
	c("config-values", "UPKG_HOST=hera", "config", "get", "table", "UPKG_HOST", "columns.find", "repology_repo"),
	c("config-get-nothing", "", "config", "get"),
	c("config-unknown-command", "", "config", "bogus"),
	c("config-defaults", "UPKG_HOST=hera", "config", "defaults"),
	c("config-current", "XDG_CONFIG_HOME=TESTDATA/config UPKG_HOST=hera UPKG_TABLE=box", "config", "current"),
	c("config-terminal", "TERM=linux LANG=C.UTF-8 UPKG_COLOR=truecolor", "config", "terminal"),
	c("config-theme-light", "", "config", "theme", "light"),
	c("config-theme-missing", "", "config", "theme", "nope"),
	c("config-edit", "XDG_CONFIG_HOME=TMP/edit-config EDITOR=true", "config", "edit"),
	c("config-edit-problems", "XDG_CONFIG_HOME=TESTDATA/config EDITOR=true", "config", "edit"),
	c("config-edit-dry-run", "XDG_CONFIG_HOME=TESTDATA/config EDITOR=nano", "-n", "config", "edit"),
	c("config-unknown", "", "config", "get", "bogus"),
	c("config-file", "XDG_CONFIG_HOME=TESTDATA/config UPKG_HOST=hera UPKG_TABLE=box", "config"),
	c("config-file-values", "XDG_CONFIG_HOME=TESTDATA/config", "config", "get", "ls_columns", "style.labels.repository", "style.fields.action.drift"),
	c("config-bad-value", "UPKG_FOOTER=many UPKG_HOST=hera", "config", "get", "footer", "host"),
	c("config-empty-value", "UPKG_TABLE= UPKG_HOST=hera", "config", "get", "table"),
	c("config-any-system", "UPKG_HOST=hera UPKG_SYSTEM=bogus", "config", "get", "system", "aur_helper"),
	c("help-config", "", "config", "-h"),
	c("help-unknown", "", "help", "frobnicate"),
	c("end-of-options", "", "--", "help"),
	c("version", "", "-V"),
	c("unknown-table-style", "UPKG_TABLE=round", "index", "ids"),
	c("unknown-search-order", "UPKG_SEARCH_ORDER=middle", "index", "ids"),
	c("unknown-system", "UPKG_SYSTEM=bogus", "index", "ids"),
	c("unknown-column", "", "-c", "name,bogus", "index"),
	c("ls-sort-unknown", "", "ls", "-s", "nope"),
	c("ls-origin-unknown", "", "ls", "--origin", "bogus"),
	c("ls-outdated-unknown", "", "ls", "--outdated", "stale"),
	c("find-origin-unknown", "", "find", "--origin", "official,bogus", "fzf"),
	c("up-sort-unknown", "", "up", "-s", "nope"),
	c("up-unknown-word", "", "up", "all"),
	c("ls-sort-ambiguous", "", "ls", "-s", "aur"),
	c("ls-sort-reverse-unknown", "", "ls", "-s", "-nope"),
	c("mark-without-option", "", "mark", "bat"),
	c("apply-arguments", "", "apply", "x"),
	c("group-gone", "", "group", "add", "base"),
	c("add-host-and-list", "", "add", "-H", "-l", "base", "bat"),
	c("rm-forget-and-host", "", "rm", "--forget", "-H", "bat"),
	c("add-forget", "", "add", "--forget", "bat"),
	c("apply-adopt-without-target", "", "apply", "--adopt"),
	c("apply-host-without-adopt", "", "apply", "-H"),
	c("apply-no-host-file", "UPKG_LISTS=TMP/none UPKG_HOST=hera", "apply"),
	c("apply-missing-list", "UPKG_LISTS=TESTDATA/lists UPKG_HOST=missing-list", "apply"),
	c("apply-cycle", "UPKG_LISTS=TESTDATA/lists UPKG_HOST=cycle", "apply"),
	c("apply-sort-unknown", "", "apply", "-s", "nope"),
	c("unknown-index-command", "", "index", "bogus"),
	// Catalog maintenance: the errors before any work.
	c("unknown-schedule-action", "", "index", "schedule", "bogus"),
	c("index-sync-arguments", "", "index", "sync", "x"),
	c("index-clean-arguments", "", "index", "clean", "x"),
	c("index-sync-no-cache", "", "index", "sync"),
	c("index-update-arguments", "", "index", "update", "x"),
	c("index-update-no-cache", "", "index", "update"),
	c("dry-run-index-update", "UPKG_CACHE=TMP/own-cache", "-n", "index", "update"),
	c("index-update-void-fails", "UPKG_CACHE=TMP/own-cache UPKG_SYSTEM=void", "index", "update"),
	// Groups.
	// Packages: the errors before any work.
	c("add-without-package", "", "add"),
	c("info-without-package", "", "info"),
	c("find-without-term", "", "find"),
	c("owner-without-file", "", "owner"),
	c("up-arguments", "", "up", "bat"),
	c("update-gone", "", "update"),
	c("clean-keep-not-number", "", "-n", "clean", "-k", "x"),
	c("names-two-prefixes", "", "names", "a", "b"),
	// Old names, kept as aliases.
	c("old-name-autoremove", "", "-n", "autoremove"),
	c("old-name-versions", "UPKG_SYSTEM=debian", "versions", "-u"),
	c("help-old-name", "", "help", "autoremove"),
	c("misspelled-old-name", "", "autoremov"),
	c("old-name-reinstall", "", "-n", "add", "--reinstall", "bat"),
}

// The commands that change the system, dry-run on every system: add by
// its alias too.
var dryRuns = [][]string{
	{"add", "bat", "delta"},
	{"add", "-f", "bat"},
	{"add", "-d", "bat", "delta"},
	{"install", "bat"},
	{"rm", "bat"},
	{"rm", "-C", "bat"},
	{"mark", "-d", "bat"},
	{"mark", "-e", "bat"},
	{"up"},
	{"up", "repos"},
	{"up", "builds"},
	{"clean"},
	{"clean", "-a"},
	{"clean", "-k", "2"},
	{"clean", "-r"},
	{"prune"},
}

// The commands with -y, whose package managers answer their own questions.
var dryRunsYes = [][]string{
	{"add", "bat", "delta"},
	{"rm", "bat"},
	{"up"},
	{"clean", "-a"},
	{"prune"},
}

// built is upkg, built once for the tests that run it.
var built struct {
	once   sync.Once
	binary string
	err    error
}

// buildUpkg builds upkg into a directory the tests share.
func buildUpkg(t *testing.T) string {
	t.Helper()
	built.once.Do(func() {
		dir, err := os.MkdirTemp("", "upkg-test")
		if err != nil {
			built.err = err
			return
		}
		built.binary = filepath.Join(dir, "upkg")
		build := exec.Command("go", "build", "-o", built.binary, ".")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			built.err = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if built.err != nil {
		t.Fatal(built.err)
	}
	return built.binary
}

func TestMain(m *testing.M) {
	flag.Parse()
	code := m.Run()
	if built.binary != "" {
		os.RemoveAll(filepath.Dir(built.binary))
	}
	os.Exit(code)
}

func TestGolden(t *testing.T) {
	dir := t.TempDir()
	binary := buildUpkg(t)
	// Stubs of sudo and the package managers: they fail, and print nothing.
	stubs := filepath.Join(dir, "bin")
	os.Mkdir(stubs, 0o755)
	for _, name := range []string{"sudo", "pacman", "yay", "paru", "paccache", "expac", "vercmp",
		"xbps-install", "xbps-query", "xbps-remove", "apt", "apt-get", "apt-cache", "dpkg",
		"dpkg-query", "dnf", "rpm", "pkg_add", "pkg_info", "pkg_delete"} {
		os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	}
	testdata, _ := filepath.Abs("testdata")
	os.Mkdir(filepath.Join(dir, "config"), 0o755)
	os.Mkdir(filepath.Join(dir, "own-cache"), 0o755)
	base := []string{
		"PATH=" + stubs + ":/usr/bin:/bin", "HOME=" + dir, "LC_ALL=C", "COLUMNS=100",
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "UPKG_CACHE=" + filepath.Join(dir, "cache"),
		"UPKG_LISTS=" + filepath.Join(testdata, "lists"),
		"UPKG_SYSTEM=arch", "UPKG_REPOLOGY=off",
	}
	cases := goldenCases
	for _, system := range []string{"arch", "void", "debian", "fedora", "openbsd"} {
		for _, args := range dryRuns {
			name := "dry-run-" + system + "-" + strings.Join(args, "-")
			cases = append(cases, goldenCase{name, []string{"UPKG_SYSTEM=" + system},
				append([]string{"-n"}, args...)})
		}
		for _, args := range dryRunsYes {
			name := "dry-run-yes-" + system + "-" + strings.Join(args, "-")
			cases = append(cases, goldenCase{name, []string{"UPKG_SYSTEM=" + system},
				append([]string{"-n", "-y"}, args...)})
		}
	}
	// Paths that differ from run to run.
	temporary := regexp.MustCompile(regexp.QuoteMeta(dir) + "|" + regexp.QuoteMeta(testdata))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(binary, tc.args...)
			cmd.Env = append([]string{}, base...)
			for _, assignment := range tc.env {
				assignment = strings.ReplaceAll(assignment, "TESTDATA", testdata)
				cmd.Env = append(cmd.Env, strings.ReplaceAll(assignment, "TMP", dir))
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			got := fmt.Sprintf("$ upkg %s\nexit %d\n--- stdout\n%s--- stderr\n%s",
				strings.Join(tc.args, " "), code, stdout.String(), stderr.String())
			got = temporary.ReplaceAllString(got, "TMP")
			// The version changes with every release and local build.
			got = strings.ReplaceAll(got, "upkg "+version+"\n", "upkg VERSION\n")
			file := filepath.Join("testdata", "golden", tc.name)
			if *rewrite {
				os.MkdirAll(filepath.Dir(file), 0o755)
				if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("no golden file: run go test ./cmd/upkg -update")
			}
			if got != string(want) {
				t.Errorf("differs from %s:\n--- got\n%s\n--- want\n%s", file, got, want)
			}
		})
	}
}
