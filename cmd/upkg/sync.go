package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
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
	"github.com/sobh/upkg/internal/web"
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
	client := popularity.New()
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
	return a.cacheDir(), set && root != ""
}

// cacheDir returns the cache's directory: UPKG_CACHE, else the system's.
func (a *app) cacheDir() string { return a.settings.Or("UPKG_CACHE", defaultCache) }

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
	// The saved ETag belongs to the URL in the stamp: a new URL downloads.
	etag := ""
	stamp, _ := os.ReadFile(filepath.Join(work, "stamp"))
	if data, err := os.ReadFile(filepath.Join(work, "etag")); err == nil && !force &&
		isDir(filepath.Join(root, "catalog")) && strings.TrimSpace(string(stamp)) == address {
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
		a.writeSnapshot(root)
		a.syncPopularity(root, force)
		return exitOK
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
	// Keep the new ETag only now that its catalog is in: a failed unpack
	// keeps the old one, so the next sync downloads again.
	if newTag != "" {
		cache.Write(filepath.Join(work, "etag"), []byte(newTag+"\n"))
	} else {
		os.Remove(filepath.Join(work, "etag"))
	}
	// The catalog changed: read the new one. A fresh list of installable
	// names, for completion.
	a.catalogLoaded = false
	os.Remove(filepath.Join(root, "names", a.system))
	a.backend().Available()
	a.writeSnapshot(root)
	a.syncPopularity(root, force)
	a.ui.Info("Synced %d packages; %d details from %s.", count, changes, a.system)
	return exitOK
}

// catalogSnapshot refreshes the snapshot of pacman's package lists, on
// Arch, as the cache's owner; quietly when there is no cache, as pacman's
// hook runs it after every transaction.
func (a *app) catalogSnapshot(args []string) int {
	if len(args) > 0 {
		a.ui.Error("catalog snapshot takes no arguments.")
		return exitUsage
	}
	root, _ := a.cacheRoot()
	if a.system != "arch" || !isDir(root) {
		return exitOK
	}
	if code, done := a.asCacheOwner("catalog", "snapshot"); done {
		return code
	}
	if a.opts.dryRun {
		a.ui.Info("Would write pacman's package lists to %s.", pkgmgr.SnapshotDir(root))
		return exitOK
	}
	a.writeSnapshot(root)
	return exitOK
}

// writeSnapshot writes the snapshot of pacman's package lists, on Arch,
// into the cache, which this user owns.
func (a *app) writeSnapshot(root string) {
	if a.system != "arch" {
		return
	}
	if pkgmgr.WritePacmanSnapshot(pkgmgr.SnapshotDir(root)) != nil {
		a.ui.Info("Cannot write the snapshot of pacman's package lists.")
	}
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
		var header http.Header
		body, header, err = web.Open(web.Slow, address, "If-None-Match", etag)
		if errors.Is(err, web.ErrNotModified) {
			return true, "", nil
		}
		if err != nil {
			return false, "", err
		}
		newTag = header.Get("ETag")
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

// syncPopularity refreshes the popularity sources, weekly, and the AUR's
// every popularity.AURHours, as search reads it; then it indexes this
// system's packages, readable by everyone.
func (a *app) syncPopularity(root string, force bool) {
	dir := filepath.Join(root, "popularity")
	if failed := popularity.New().Refresh(dir, force); len(failed) > 0 {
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
