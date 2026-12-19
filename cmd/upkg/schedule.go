package main

import (
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/output"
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

// catalogSchedule turns the daily sync on or off, or prints its state.
func (a *app) catalogSchedule(args []string) int {
	word := "status"
	if len(args) > 0 {
		word = args[0]
	}
	action, err := expandCommand(word, []string{"on", "off", "status"})
	if err != nil {
		a.ui.Error("%v", err)
		return exitUsage
	}
	method := scheduleMethod()
	if action == "status" {
		return a.scheduleStatus(method)
	}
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
		if line != "" && !strings.HasSuffix(line, "# upkg catalog sync") {
			lines = append(lines, line)
		}
	}
	if on {
		self, _ := os.Executable()
		job := fmt.Sprintf("%d %d * * * %s catalog sync 2>&1 | logger -t upkg-sync # upkg catalog sync",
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

// scheduleStatus prints the sync's state: its method, whether it is on,
// where it logs, the last sync and its source, and the synced catalog.
func (a *app) scheduleStatus(method string) int {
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
			if strings.Contains(string(out), "# upkg catalog sync\n") || strings.HasSuffix(string(out), "# upkg catalog sync") {
				state = "enabled"
			}
		} else {
			state = "unknown: crontab -u " + syncUser + " -l as root shows it"
		}
	}
	last, source := "never", ""
	stamp := filepath.Join(root, "sync", "stamp")
	if info, err := os.Stat(stamp); err == nil {
		last = info.ModTime().Format("Jan _2 15:04")
		data, _ := os.ReadFile(stamp)
		source = strings.TrimSpace(string(data))
	}
	files, _ := filepath.Glob(filepath.Join(root, "catalog", "*"))
	t := output.Table{
		Fields: []string{"name", "directory", "method", "schedule", "log", "last_sync", "source", "packages"},
		Rows: [][]string{{"catalog", filepath.Join(root, "catalog"), method, state, log, last, source,
			strconv.Itoa(len(regularFiles(files)))}},
	}
	return a.done(a.render(t, true, a.opts.columns))
}

// catalogClean removes the expired Repology answers and name lists, and
// the leftovers of interrupted downloads; with -a every answer and list.
func (a *app) catalogClean(args []string) int {
	all := false
	rest, code, ok := a.flags(args, "a", func(byte, string) { all = true })
	if !ok {
		return code
	}
	if len(rest) > 0 {
		a.ui.Error("catalog clean takes no arguments.")
		return exitUsage
	}
	again := []string{"catalog", "clean"}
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
	switch {
	case len(files) == 0:
		a.ui.Info("Nothing to clean.")
	case a.opts.dryRun:
		a.ui.Info("Would remove %d files.", len(files))
	default:
		for _, file := range files {
			os.Remove(file)
		}
		a.ui.Info("Removed %d files.", len(files))
	}
	a.cacheSummary(root)
	return exitOK
}

// cleanable reports a file catalog clean removes.
func (a *app) cleanable(root, path string, all bool) bool {
	relative, _ := filepath.Rel(root, path)
	dir := strings.SplitN(relative, string(os.PathSeparator), 2)[0]
	base := filepath.Base(path)
	if all {
		return dir == "repology" || dir == "names"
	}
	if strings.HasSuffix(base, ".part") || strings.HasSuffix(base, ".trim") {
		return true
	}
	switch dir {
	case "repology":
		return base != ".last" && !cache.Fresh(path, cacheDays)
	case "names":
		return !cache.Fresh(path, namesDays)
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
