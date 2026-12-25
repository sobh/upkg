package main

import (
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/popularity"
	"github.com/sobh/upkg/internal/system"
)

// The index's sync: who runs it, its timer, and how long a lock and an
// answer last.
const (
	syncUser    = "_upkg"
	syncTimer   = "upkg-sync.timer"
	lockMinutes = 120
	cacheDays   = 7
)

// obsolete are what older versions kept in the cache, relative to it, once
// cache.Migrate moved what it moves: the index replaced the snapshot, the
// popularity's index, the names, and its own directory; file dates
// replaced the popularity's stamp, and popcon.tsv's first line
// popcon.total; there are no package files to sync any more.
var obsolete = []string{
	"snapshot", "names", "index", "sync", "catalog", "popularity", "sources/packages",
	"sources/popularity/index.tsv", "sources/popularity/stamp", "sources/popularity/popcon.total",
}

// removeExpired removes the cache's expired files, as index clean does,
// so that the cache does not grow without bounds.
func (a *app) removeExpired(root string) {
	for _, file := range a.cleanableFiles(root, false) {
		os.Remove(file)
	}
}

// removeObsolete removes what older versions kept in the cache; their
// popcon.total once popcon.tsv has the total.
func removeObsolete(root string) {
	for _, path := range obsolete {
		if path == "sources/popularity/popcon.total" && !popularity.HasTotal(filepath.Join(cache.Popularity(root), "popcon.tsv")) {
			continue
		}
		os.RemoveAll(filepath.Join(root, path))
	}
}

// cacheRoot returns the cache's directory, and whether UPKG_CACHE set it.
func (a *app) cacheRoot() (string, bool) {
	root, set := a.settings.Lookup("UPKG_CACHE")
	return a.cacheDir(), set && root != ""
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

// cacheDir returns the cache's directory: UPKG_CACHE, else the system's.
func (a *app) cacheDir() string { return a.settings.Or("UPKG_CACHE", defaultCache) }

// indexSync refreshes the popularity tables, as the cache's owner: Arch's
// and Debian's weekly, the AUR's daily, all of them with force; then it
// builds the index, and removes the cache's expired files.
func (a *app) indexSync(args []string, force bool) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	again := []string{"index", "sync"}
	if force {
		again = append(again, "-f")
	}
	if code, done := a.asCacheOwner(again...); done {
		return code
	}
	root, _ := a.cacheRoot()
	if a.opts.dryRun {
		a.ui.Info("Would refresh the popularity tables in %s, and build the index.", cache.Popularity(root))
		return exitOK
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return a.failure(err)
	}
	cache.Migrate(root)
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
	a.syncPopularity(root, force)
	a.writeIndex(root, true)
	a.removeExpired(root)
	removeObsolete(root)
	return exitOK
}

// indexUpdate builds the package index from the sources on this system,
// as the cache's owner; quietly when there is no cache, as pacman's hook
// runs it after every transaction.
func (a *app) indexUpdate(args []string) int {
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	root, _ := a.cacheRoot()
	if !isDir(root) {
		return exitOK
	}
	if code, done := a.asCacheOwner("index", "update"); done {
		return code
	}
	if a.opts.dryRun {
		a.ui.Info("Would write the package index to %s.", index.File(root))
		return exitOK
	}
	cache.Migrate(root)
	a.writeIndex(root, false)
	return exitOK
}

// writeIndex writes the package index into the cache, which this user
// owns: every installable package's line, from the package manager, with
// its popularity; with loud, it says how many.
func (a *app) writeIndex(root string, loud bool) {
	begun, err := index.Begin(root)
	if err != nil {
		a.ui.Info("Cannot write the package index.")
		return
	}
	b, ok := a.backend().(pkgmgr.Indexer)
	if !ok {
		return
	}
	rows, dbs, err := b.IndexRows()
	if err != nil {
		a.ui.Info("Cannot read the package lists into the index.")
		return
	}
	var names []string
	seen := map[string]bool{}
	for _, row := range rows {
		if !seen[row[index.Name]] {
			seen[row[index.Name]] = true
			names = append(names, row[index.Name])
		}
	}
	// The homepages: the package manager's lines', else its own.
	homepages := map[string]popularity.Homepage{}
	if len(dbs) > 0 {
		for _, row := range rows {
			if _, seen := homepages[row[index.Name]]; !seen && row[index.Repository] != "aur" {
				homepages[row[index.Name]] = popularity.Homepage{Page: row[index.Page], Home: row[index.URL]}
			}
		}
	} else if b, ok := a.backend().(pkgmgr.Homepager); ok {
		homepages = b.AllHomepages()
	}
	fields := popularity.Fields(a.system, names, homepages, popularity.Read(cache.Popularity(root)))
	for _, row := range rows {
		copy(row[index.ArchInstalls:], fields[row[index.Name]])
	}
	if err := index.Write(root, rows, dbs, begun); err != nil {
		a.ui.Info("Cannot write the package index.")
		return
	}
	removeObsolete(root)
	if loud {
		a.ui.Info("Indexed %d packages.", len(names))
	}
}

// syncPopularity refreshes the popularity sources, Arch's and Debian's
// weekly and the AUR's daily, readable by everyone.
func (a *app) syncPopularity(root string, force bool) {
	dir := cache.Popularity(root)
	if failed := popularity.New().Refresh(dir, force); len(failed) > 0 {
		a.ui.Info("Keeping the last popularity of: %s.", strings.Join(failed, " "))
	}
	readable(dir)
}
