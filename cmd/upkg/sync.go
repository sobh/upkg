package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/catalog"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/popularity"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/update"
)

// The catalog sync: who runs it, where the catalog comes from, and its
// timer.
const (
	syncUser    = "_upkg"
	syncURL     = "https://codeload.github.com/sobh/upkg/tar.gz/refs/heads/main"
	syncTimer   = "upkg-sync.timer"
	lockMinutes = 120
	cacheDays   = 7
	namesDays   = 1
)

// updateOptions reads -f and -j for catalog update and sync, and -l and -v
// for sync.
func (a *app) updateOptions(args []string, spec string, jobs int) (u *update.Updater, rest []string, code int, ok bool) {
	u = &update.Updater{Jobs: jobs, Lookups: true}
	jobsText := strconv.Itoa(jobs)
	rest, code, ok = a.flags(args, spec, func(flag byte, value string) {
		switch flag {
		case 'f':
			u.Force = true
		case 'j':
			jobsText = value
		case 'l':
			u.Lookups = false
		case 'v':
			u.Verbose = true
		}
	})
	if !ok {
		return nil, nil, code, false
	}
	n, err := strconv.Atoi(jobsText)
	if err != nil || n < 1 || strings.ContainsAny(jobsText, "+-") {
		a.ui.Error("-j needs a positive number: %s", jobsText)
		return nil, nil, exitUsage, false
	}
	u.Jobs = n
	return u, rest, 0, true
}

// updater completes an Updater for this system.
func (a *app) updater(u *update.Updater) (*update.Updater, error) {
	source, ok := a.backend().(update.Source)
	if !ok || a.system == "openbsd" {
		return nil, &pkgmgr.Problem{Message: fmt.Sprintf("catalog update does not support %s.", a.system), Code: exitUnsupported}
	}
	u.System, u.Source, u.DryRun = a.system, source, a.opts.dryRun
	u.Info, u.Log = a.ui.Info, os.Stderr
	u.RepoFor = a.repologyRepo
	if a.settings.Get("UPKG_REPOLOGY") != "off" {
		u.Repology = a.repology()
	}
	return u, nil
}

// catalogUpdate fills the details of a directory of package files, the
// catalog that came with upkg by default.
func (a *app) catalogUpdate(args []string) int {
	u, rest, code, ok := a.updateOptions(args, "fj:", 8)
	if !ok {
		return code
	}
	u.Verbose = true
	directory := a.locations().Shipped()
	if len(rest) > 0 {
		directory = rest[0]
	}
	if !writableDir(directory) {
		a.ui.Error("Cannot read and write the directory '%s'.", directory)
		return exitUnsupported
	}
	u, err := a.updater(u)
	if err != nil {
		return a.failure(err)
	}
	if _, err := u.Run(directory); err != nil {
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	return exitOK
}

func writableDir(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir() && syscall.Access(dir, 2) == nil
}

// catalogRank writes the rank of each package file in a directory, from
// its share of Arch's and Debian's systems that have it installed, as the
// popularity index does.
func (a *app) catalogRank(args []string) int {
	directory := a.locations().Shipped()
	if len(args) > 0 {
		directory = args[0]
	}
	if !writableDir(directory) {
		a.ui.Error("Cannot read and write the directory '%s'.", directory)
		return exitUnsupported
	}
	temp, err := os.MkdirTemp("", "upkg-rank")
	if err != nil {
		return a.failure(err)
	}
	defer os.RemoveAll(temp)
	a.ui.Info("Downloading pkgstats, popcon, and the AUR's packages...")
	client := popularity.New(userAgent)
	for name, fetch := range map[string]func(string) error{
		"pkgstats": client.FetchPkgstats, "popcon": client.FetchPopcon, "aur": client.FetchAUR,
	} {
		if fetch(temp) != nil {
			a.ui.Error("Cannot download %s.", name)
			return exitUnsupported
		}
	}
	sources := popularity.Read(temp)
	files, _ := filepath.Glob(filepath.Join(directory, "*"))
	table, err := catalog.Table(regularFiles(files))
	if err != nil {
		return a.failure(err)
	}
	ranked, changed := 0, 0
	for _, row := range table.Rows {
		arch := firstOf(table.Get(row, "arch"))
		aur := firstOf(table.Get(row, "aur"))
		if arch == "" {
			arch = aur
		}
		if arch == "" {
			continue
		}
		if aur == "" {
			aur = arch
		}
		ranked++
		_, rank := sources.Popularity(popularity.Names{Arch: arch, Debian: firstOf(table.Get(row, "debian")), AUR: aur})
		if rank == "" || rank == table.Get(row, "rank") {
			continue
		}
		changed++
		if a.opts.dryRun {
			fmt.Printf("%s: rank: %s\n", row[0], rank)
			continue
		}
		if err := update.SetField(filepath.Join(directory, row[0]), "rank", rank); err != nil {
			return a.failure(err)
		}
	}
	a.ui.Info("Ranked %d packages; %d changed.", ranked, changed)
	return exitOK
}

func firstOf(cell string) string {
	if f := strings.Fields(cell); len(f) > 0 {
		return f[0]
	}
	return ""
}

func regularFiles(paths []string) []string {
	var files []string
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			files = append(files, p)
		}
	}
	return files
}

// cacheRoot returns the cache's directory, and whether UPKG_CACHE set it.
func (a *app) cacheRoot() (string, bool) {
	root, set := a.settings.Lookup("UPKG_CACHE")
	if !set || root == "" {
		return cache.Default, false
	}
	return root, true
}

// asCacheOwner runs this upkg command again as the cache's owner: with su
// as root, else with doas or sudo. It returns done when it ran it, or
// when there is no cache.
func (a *app) asCacheOwner(args ...string) (code int, done bool) {
	root, _ := a.cacheRoot()
	info, err := os.Stat(root)
	if err != nil {
		a.ui.Error("There is no cache %s: install upkg's package, or run install.sh -S.", root)
		return exitUnsupported, true
	}
	owner := ownerName(info)
	me, _ := user.Current()
	if me != nil && owner == me.Username {
		return 0, false
	}
	self, _ := os.Executable()
	command := append([]string{"env", "UPKG_CACHE=" + root, self}, args...)
	if os.Geteuid() == 0 {
		err = a.runner.Run("su", "-s", "/bin/sh", owner, "-c", system.Quote(command...))
	} else {
		var root string
		root, err = a.runner.RootCommand()
		if err == nil {
			err = a.runner.Run(append([]string{root, "-u", owner}, command...)...)
		}
	}
	if err != nil {
		return a.failure(err), true
	}
	return exitOK, true
}

func ownerName(info fs.FileInfo) string {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if u, err := user.LookupId(strconv.Itoa(int(stat.Uid))); err == nil {
			return u.Username
		}
		return strconv.Itoa(int(stat.Uid))
	}
	return ""
}

// catalogSync downloads the catalog, refreshes it from this system, puts
// it in the cache, where it replaces the catalog that came with upkg, and
// indexes the popularity of this system's packages.
func (a *app) catalogSync(args []string) int {
	u, rest, code, ok := a.updateOptions(args, "fj:lv", 4)
	if !ok {
		return code
	}
	if len(rest) > 0 {
		a.ui.Error("catalog sync takes no arguments.")
		return exitUsage
	}
	again := []string{"catalog", "sync", "-j", strconv.Itoa(u.Jobs)}
	if u.Force {
		again = append(again, "-f")
	}
	if !u.Lookups {
		again = append(again, "-l")
	}
	if u.Verbose {
		again = append(again, "-v")
	}
	if code, done := a.asCacheOwner(again...); done {
		return code
	}
	force := u.Force
	root, _ := a.cacheRoot()
	work := filepath.Join(root, "sync")
	address := a.settings.Or("UPKG_SYNC_URL", syncURL)
	if a.opts.dryRun {
		a.ui.Info("Would download %s, refresh it from %s, and put it in %s.", address, a.system,
			filepath.Join(root, "catalog"))
		return exitOK
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return a.failure(err)
	}
	// One sync at a time; a lock older than lockMinutes was left behind.
	lock := filepath.Join(root, "sync.lock")
	if info, err := os.Stat(lock); err == nil && time.Since(info.ModTime()) > lockMinutes*time.Minute {
		os.Remove(lock)
	}
	if os.Mkdir(lock, 0o755) != nil {
		a.ui.Error("Another sync is running (%s).", lock)
		return exitUnsupported
	}
	defer os.Remove(lock)

	// Download, unless the catalog is there and the server says it has not
	// changed since.
	a.ui.Info("Downloading %s...", address)
	etag := ""
	if data, err := os.ReadFile(filepath.Join(work, "etag")); err == nil && !force &&
		isDir(filepath.Join(root, "catalog")) {
		etag = strings.TrimSpace(string(data))
	}
	tarball := filepath.Join(work, "catalog.tar.gz")
	unchanged, newTag, err := download(address, tarball, etag)
	if err != nil {
		a.ui.Error("Cannot download %s.", address)
		return exitUnsupported
	}
	if unchanged {
		cache.Write(filepath.Join(work, "stamp"), []byte(address+"\n"))
		a.ui.Info("The catalog is up to date.")
		a.syncPopularity(root, force)
		return exitOK
	}
	if newTag != "" {
		cache.Write(filepath.Join(work, "etag"), []byte(newTag+"\n"))
	}

	fresh := filepath.Join(work, "catalog.new")
	os.RemoveAll(fresh)
	defer os.RemoveAll(fresh)
	count, err := unpackPackages(tarball, fresh)
	if err != nil {
		a.ui.Error("Cannot unpack the download.")
		return exitUnsupported
	}
	if count == 0 {
		a.ui.Error("The download has no packages/.")
		return exitUnsupported
	}

	// Refresh from this system, and fill what is missing; a failure keeps
	// the catalog as downloaded.
	changes := 0
	u.Gaps, u.Force = true, false
	if full, err := a.updater(u); err == nil {
		made, err := full.Run(fresh)
		changes = len(made)
		if err != nil {
			a.ui.Info("Keeping the catalog as downloaded.")
		}
	} else {
		a.ui.Info("Keeping the catalog as downloaded.")
	}

	// Swap the new catalog in.
	readable(fresh)
	current, old := filepath.Join(root, "catalog"), filepath.Join(root, "catalog.old")
	os.RemoveAll(old)
	if isDir(current) {
		os.Rename(current, old)
	}
	if err := os.Rename(fresh, current); err != nil {
		return a.failure(err)
	}
	os.RemoveAll(old)
	os.Remove(tarball)
	cache.Write(filepath.Join(work, "stamp"), []byte(address+"\n"))
	// The catalog changed: read the new one. A fresh list of installable
	// names, for completion.
	a.catalogLoaded = false
	os.Remove(filepath.Join(root, "names", a.system))
	a.backend().Available()
	a.syncPopularity(root, force)
	a.ui.Info("Synced %d packages; %d details from %s.", count, changes, a.system)
	return exitOK
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// readable makes a directory's files readable by everyone.
func readable(dir string) {
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			os.Chmod(path, 0o755)
		} else {
			os.Chmod(path, 0o644)
		}
		return nil
	})
}

// download fetches a URL into a file, unless its ETag is unchanged; file:
// URLs copy the file.
func download(address, file, etag string) (unchanged bool, newTag string, err error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return false, "", err
	}
	var body io.ReadCloser
	if parsed.Scheme == "file" {
		body, err = os.Open(parsed.Path)
		if err != nil {
			return false, "", err
		}
	} else {
		request, err := http.NewRequest("GET", address, nil)
		if err != nil {
			return false, "", err
		}
		request.Header.Set("User-Agent", userAgent)
		if etag != "" {
			request.Header.Set("If-None-Match", etag)
		}
		response, err := (&http.Client{Timeout: 5 * time.Minute}).Do(request)
		if err != nil {
			return false, "", err
		}
		if response.StatusCode == http.StatusNotModified {
			response.Body.Close()
			return true, "", nil
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return false, "", errors.New(response.Status)
		}
		body, newTag = response.Body, response.Header.Get("ETag")
	}
	defer body.Close()
	out, err := os.Create(file)
	if err != nil {
		return false, "", err
	}
	_, err = io.Copy(out, body)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return false, newTag, err
}

// unpackPackages writes the package files of a tarball, whose one top
// directory holds packages/, into a directory; it returns their number.
func unpackPackages(tarball, dir string) (int, error) {
	f, err := os.Open(tarball)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	reader := tar.NewReader(gz)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	count := 0
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return count, err
		}
		parts := strings.Split(strings.Trim(header.Name, "/"), "/")
		if len(parts) != 3 || parts[1] != "packages" || header.Typeflag != tar.TypeReg {
			continue
		}
		name := parts[2]
		if name == "" || name == "." || name == ".." || strings.ContainsRune(name, os.PathSeparator) {
			continue
		}
		out, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return count, err
		}
		_, err = io.Copy(out, io.LimitReader(reader, 1<<20))
		out.Close()
		if err != nil {
			return count, err
		}
		count++
	}
}

// syncPopularity refreshes the popularity sources, weekly, and indexes
// this system's packages, readable by everyone.
func (a *app) syncPopularity(root string, force bool) {
	dir := filepath.Join(root, "popularity")
	if failed := popularity.New(userAgent).Refresh(dir, force); len(failed) > 0 {
		a.ui.Info("Keeping the last popularity of: %s.", strings.Join(failed, " "))
	}
	sources := popularity.Read(dir)
	if sources.Empty() {
		return
	}
	cat := a.catalogTable()
	if cat == nil {
		cat = &output.Table{}
	}
	names := a.backend().Available()
	behind := a.behindUpstream(*cat)
	homepages := map[string]popularity.Homepage{}
	if b, ok := a.backend().(pkgmgr.Homepager); ok {
		homepages = b.AllHomepages()
	}
	if err := popularity.Index(dir, a.system, *cat, names, behind, homepages, sources); err != nil {
		a.ui.Info("Cannot index the popularity of this system's packages.")
	}
	readable(dir)
	a.ui.Info("Indexed the popularity of %d packages.", len(names))
}

// behindUpstream returns the catalog's packages whose version on this
// system is behind the project's newest release, as this system's names,
// from Repology.
func (a *app) behindUpstream(cat output.Table) map[string]bool {
	behind := map[string]bool{}
	if a.settings.Get("UPKG_REPOLOGY") == "off" {
		return behind
	}
	repo := a.repologyRepo(a.system)
	for _, row := range cat.Rows {
		project, cell := cat.Get(row, "repology"), cat.Get(row, a.system)
		if project == "" || cell == "" {
			continue
		}
		names := " " + cell + " "
		for _, p := range a.repology().Project(project) {
			if p.Repo != repo || p.Status != "outdated" {
				continue
			}
			name := p.Binname
			if name == "" {
				name = p.Srcname
			}
			if name != "" && strings.Contains(names, " "+name+" ") {
				behind[name] = true
			}
		}
	}
	return behind
}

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
