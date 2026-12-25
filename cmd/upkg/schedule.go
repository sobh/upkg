package main

import (
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/popularity"
	"github.com/sobh/upkg/internal/system"
)

// scheduleMethod returns the method that schedules syncs: systemd when it
// runs the system, else cron.
func scheduleMethod() string {
	if isDir("/run/systemd/system") {
		if _, err := exec.LookPath("systemctl"); err == nil {
			return "systemd"
		}
	}
	return "cron"
}

// indexSchedule turns the daily sync on or off, or prints its state.
func (a *app) indexSchedule(args []string) int {
	if len(args) == 0 {
		return a.indexStatus()
	}
	action := args[0]
	if len(args) > 1 || !slices.Contains([]string{"on", "off"}, action) {
		return a.usage("%s takes on or off.", a.name())
	}
	var err error
	method := scheduleMethod()
	if _, err := user.Lookup(syncUser); err != nil {
		a.ui.Error("There is no %s user: install upkg's package, or run install.sh -S.", syncUser)
		return exitUnsupported
	}
	switch method + "/" + action {
	case "systemd/on":
		err = a.runner.RunRoot("systemctl", "enable", "--now", syncTimer)
	case "systemd/off":
		err = a.runner.RunRoot("systemctl", "disable", "--now", syncTimer)
	default:
		if _, lookErr := exec.LookPath("crontab"); lookErr != nil {
			a.ui.Error("There is no crontab: install a cron daemon.")
			return exitUnsupported
		}
		err = a.scheduleCron(action == "on")
	}
	if err != nil {
		return a.failure(err)
	}
	a.ui.Info("The daily sync is %s.", action)
	return exitOK
}

// scheduleCron adds or removes upkg's line in the sync user's crontab: a
// random time of day, so that not every machine asks at once, its
// messages to syslog, tagged upkg-sync.
func (a *app) scheduleCron(on bool) error {
	root, err := a.runner.RootCommand()
	if err != nil {
		return err
	}
	read := []string{"crontab", "-u", syncUser, "-l"}
	if root != "" {
		read = append([]string{root}, read...)
	}
	current, _ := exec.Command(read[0], read[1:]...).Output()
	var lines []string
	for _, line := range strings.Split(string(current), "\n") {
		if line != "" && !strings.HasSuffix(line, "# upkg index sync") {
			lines = append(lines, line)
		}
	}
	if on {
		self, _ := os.Executable()
		// The mark, "# upkg index sync", finds the line again.
		job := fmt.Sprintf("%d %d * * * %s index sync 2>&1 | logger -t upkg-sync # upkg index sync",
			rand.Intn(60), rand.Intn(24), system.Quote(self))
		lines = append(lines, job)
	}
	if len(lines) == 0 {
		return a.runner.RunRoot("crontab", "-u", syncUser, "-r")
	}
	a.runner.In = strings.NewReader(strings.Join(lines, "\n") + "\n")
	defer func() { a.runner.In = os.Stdin }()
	return a.runner.RunRoot("crontab", "-u", syncUser, "-")
}

// indexStatus prints the index's state: where it is, its packages, when it
// was built and whether it is current; the package files it was built
// from; and the sync's method, whether it is on, where it logs, and the
// last sync and its source.
func (a *app) indexStatus() int {
	method := scheduleMethod()
	root, _ := a.cacheRoot()
	state, log := "", ""
	switch method {
	case "systemd":
		log = "journalctl -u upkg-sync.service"
		out, _ := exec.Command("systemctl", "is-enabled", syncTimer).Output()
		state = strings.TrimSpace(string(out))
		if state == "" || state == "not-found" {
			state = "not installed"
		}
		// An enabled timer can still have stopped, and the last sync can
		// have failed.
		if state == "enabled" {
			active, _ := exec.Command("systemctl", "is-active", syncTimer).Output()
			result, _ := exec.Command("systemctl", "show", "-p", "Result", "--value",
				strings.TrimSuffix(syncTimer, ".timer")+".service").Output()
			switch a, r := strings.TrimSpace(string(active)), strings.TrimSpace(string(result)); {
			case a != "active":
				state = "enabled, but " + a + ": sudo systemctl restart " + syncTimer
			case r != "" && r != "success":
				state = "enabled; the last sync failed (" + r + "): see the log"
			}
		}
	default:
		log = "syslog, tagged upkg-sync"
		if os.Geteuid() == 0 {
			out, _ := exec.Command("crontab", "-u", syncUser, "-l").Output()
			state = "disabled"
			if strings.Contains(string(out), "# upkg index sync\n") || strings.HasSuffix(string(out), "# upkg index sync") {
				state = "enabled"
			}
		} else {
			state = "unknown: crontab -u " + syncUser + " -l as root shows it"
		}
	}
	last := "never"
	source, _, when := readSyncState(root)
	if !when.IsZero() {
		last = when.Format("Jan _2 15:04")
	}
	built, packages, current := "never", "0", "no"
	file := index.File(root)
	if info, err := os.Stat(file); err == nil {
		built = info.ModTime().Format("Jan _2 15:04")
		x := index.Read(root)
		packages = strconv.Itoa(len(x.Names("")))
		if x.Current() {
			current = "yes"
		}
	}
	files := a.locations().Shared()
	t := output.Table{
		Fields: []string{"name", "file", "packages", "built", "current", "package_files", "files",
			"method", "schedule", "log", "last_sync", "source"},
		Rows: [][]string{{"index", file, packages, built, current, files,
			strconv.Itoa(len(catalog.PackageFiles(files))), method, state, log, last, source}},
	}
	return a.done(a.render(t, true, a.opts.columns))
}

// indexClean removes the expired Repology answers and name lists, and
// the leftovers of interrupted downloads; with -a every answer and list.
func (a *app) indexClean(args []string, all bool) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	again := []string{"index", "clean"}
	if all {
		again = append(again, "-a")
	}
	if code, done := a.asCacheOwner(again...); done {
		return code
	}
	root, _ := a.cacheRoot()
	if !isDir(root) {
		return exitOK
	}
	files := a.cleanableFiles(root, all)
	switch {
	case len(files) == 0:
		a.ui.Info("Nothing to clean.")
	case a.opts.dryRun:
		a.ui.Info("Would remove %d files.", len(files))
	default:
		for _, file := range files {
			os.Remove(file)
		}
		removeObsolete(root)
		a.ui.Info("Removed %d files.", len(files))
	}
	a.cacheSummary(root)
	return exitOK
}

// cleanableFiles returns the files catalog clean removes, as cleanable
// tells.
func (a *app) cleanableFiles(root string, all bool) []string {
	var files []string
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if a.cleanable(root, path, all) {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// cleanable reports a file catalog clean removes.
func (a *app) cleanable(root, path string, all bool) bool {
	relative, _ := filepath.Rel(root, path)
	dir := strings.SplitN(relative, string(os.PathSeparator), 2)[0]
	base := filepath.Base(path)
	if relative := filepath.ToSlash(relative); slices.Contains(obsolete, dir) || slices.Contains(obsolete, relative) {
		return relative != "sources/popularity/popcon.total" ||
			popularity.HasTotal(filepath.Join(cache.Popularity(root), "popcon.tsv"))
	}
	if all {
		return dir == "repology"
	}
	if strings.HasSuffix(base, ".part") || strings.HasSuffix(base, ".trim") {
		return true
	}
	switch dir {
	case "repology":
		return base != ".last" && !cache.Fresh(path, cacheDays)
	}
	return false
}

// cacheSummary prints the cache's files, expired ones, and size.
func (a *app) cacheSummary(root string) {
	if !isDir(root) {
		a.ui.Info("The cache %s is empty.", root)
		return
	}
	files, expired := 0, 0
	var size int64
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := d.Info(); err == nil {
			size += (info.Size() + 1023) / 1024 * 1024
		}
		if d.IsDir() || d.Name() == ".last" {
			return nil
		}
		files++
		if a.cleanable(root, path, false) && !strings.HasSuffix(d.Name(), ".part") &&
			!strings.HasSuffix(d.Name(), ".trim") {
			expired++
		}
		return nil
	})
	a.ui.Info("The cache %s has %d files, %d expired, %d KiB.", root, files, expired, size/1024)
}
