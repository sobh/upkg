package main

import (
	"archive/tar"
	"bytes"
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
	"github.com/sobh/upkg/internal/index"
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
)

// obsolete are what older versions kept in the cache, relative to it, once
// cache.Migrate moved what it moves: the index replaced the snapshot, the
// popularity's index, the names, and its own directory; .sync in the
// package files replaced sync/; file dates replaced the popularity's
// stamp, and popcon.tsv's first line popcon.total.
var obsolete = []string{
	"snapshot", "names", "index", "sync", "catalog", "popularity",
	"sources/popularity/index.tsv", "sources/popularity/stamp", "sources/popularity/popcon.total",
}

// packageFiles returns the package files' fields the index keeps, by this
// system's names for them, the first file's of a name: id, category, tags,
// loc, language, and rank. On Arch, the AUR's names count too.
func packageFiles(cat output.Table, system string) map[string][6]string {
	files := map[string][6]string{}
	for _, row := range cat.Rows {
		names := cat.Get(row, system)
		if system == "arch" {
			names += " " + cat.Get(row, "aur")
		}
		f := [6]string{row[0], cat.Get(row, "category"), cat.Get(row, "tags"), cat.Get(row, "loc"),
			cat.Get(row, "language"), cat.Get(row, "rank")}
		for _, name := range strings.Fields(names) {
			if _, seen := files[name]; !seen {
				files[name] = f
			}
		}
	}
	return files
}

// syncState is the file in the synced catalog that holds where it came
// from and its ETag, tab-separated; its date is the last sync's.
const syncState = ".sync"

// readSyncState returns the synced catalog's URL and ETag, and when it
// was last synced; empty without a synced catalog.
func readSyncState(root string) (address, etag string, when time.Time) {
	file := filepath.Join(cache.Packages(root), syncState)
	data, err := os.ReadFile(file)
	if err != nil {
		return "", "", time.Time{}
	}
	address, etag, _ = strings.Cut(strings.TrimSpace(string(data)), "\t")
	if info, err := os.Stat(file); err == nil {
		when = info.ModTime()
	}
	return address, etag, when
}

// writeSyncState writes a catalog's URL and ETag into it, dated now.
func writeSyncState(dir, address, etag string) {
	cache.Write(filepath.Join(dir, syncState), []byte(address+"\t"+etag+"\n"))
}

// removeExpired removes the cache's expired files, as catalog clean does,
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

// updateOptions are catalog fill's and sync's options: -f and -j, and
// for sync -l and -v.
type updateOptions struct {
	force, local, verbose bool
	jobs                  string
}

// newUpdater returns an Updater with the options, or reports a bad -j.
func (a *app) newUpdater(o updateOptions) (*update.Updater, bool) {
	n, err := strconv.Atoi(o.jobs)
	if err != nil || n < 1 || strings.ContainsAny(o.jobs, "+-") {
		a.usage("Option -j needs a positive number: %s", o.jobs)
		return nil, false
	}
	return &update.Updater{Jobs: n, Force: o.force, Lookups: !o.local, Verbose: o.verbose}, true
}

// updater completes an Updater for this system.
func (a *app) updater(u *update.Updater) (*update.Updater, error) {
	source, ok := a.backend().(update.Source)
	if !ok || a.system == "openbsd" {
		return nil, &pkgmgr.Problem{Message: fmt.Sprintf("index fill does not support %s.", a.system), Code: exitUnsupported}
	}
	u.System, u.Source, u.DryRun = a.system, source, a.opts.dryRun
	u.Info, u.Log = a.ui.Info, os.Stderr
	u.RepoFor = a.repologyRepo
	if a.settings.Get("UPKG_REPOLOGY") != "off" {
		u.Repology = a.repology()
	}
	return u, nil
}

// indexFill fills the details of a directory of package files, the
// catalog that came with upkg by default.
func (a *app) indexFill(args []string, o updateOptions) int {
	u, ok := a.newUpdater(o)
	if !ok {
		return exitUsage
	}
	u.Verbose = true
	directory := a.locations().Shipped()
	if len(args) > 0 {
		directory = args[0]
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

// indexRank writes the rank of each package file in a directory, from
// its share of Arch's and Debian's systems that have it installed, as the
// popularity index does.
func (a *app) indexRank(args []string) int {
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
	table, err := catalog.Table(catalog.PackageFiles(directory))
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
		if err := update.SetField(catalog.File(directory, row[0]), "rank", rank); err != nil {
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

// indexSync downloads the catalog, refreshes it from this system, puts
// it in the cache, where it replaces the catalog that came with upkg, and
// indexes the popularity of this system's packages.
func (a *app) indexSync(args []string, o updateOptions) int {
	u, ok := a.newUpdater(o)
	if !ok {
		return exitUsage
	}
	if len(args) > 0 {
		return a.usage("%s takes no arguments.", a.name())
	}
	again := []string{"index", "sync", "-j", strconv.Itoa(u.Jobs)}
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
	address := a.settings.Or("UPKG_SYNC_URL", syncURL)
	if a.opts.dryRun {
		a.ui.Info("Would download %s, refresh it from %s, and put it in %s.", address, a.system,
			cache.Packages(root))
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

	// Download, unless the catalog is there and the server says it has not
	// changed since.
	a.ui.Info("Downloading %s...", address)
	// The saved ETag belongs to the saved URL: a new URL downloads.
	etag := ""
	if from, tag, _ := readSyncState(root); !force && from == address {
		etag = tag
	}
	tarball := filepath.Join(root, "sources", "packages.tar.gz.part")
	defer os.Remove(tarball)
	unchanged, newTag, err := download(address, tarball, etag)
	if err != nil {
		a.ui.Error("Cannot download %s.", address)
		return exitUnsupported
	}
	if unchanged {
		writeSyncState(cache.Packages(root), address, etag)
		a.ui.Info("The package files are up to date.")
		a.syncPopularity(root, force)
		a.writeIndex(root, true)
		a.removeExpired(root)
		return exitOK
	}
	fresh := cache.Packages(root) + ".new"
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
			a.ui.Info("Keeping the package files as downloaded.")
		}
	} else {
		a.ui.Info("Keeping the package files as downloaded.")
	}

	// Swap the new catalog in, with where it came from.
	readable(fresh)
	writeSyncState(fresh, address, newTag)
	current, old := cache.Packages(root), cache.Packages(root)+".old"
	os.RemoveAll(old)
	if isDir(current) {
		os.Rename(current, old)
	}
	if err := os.Rename(fresh, current); err != nil {
		return a.failure(err)
	}
	os.RemoveAll(old)
	// The catalog changed: read the new one.
	a.catalogLoaded = false
	a.syncPopularity(root, force)
	a.writeIndex(root, true)
	a.removeExpired(root)
	a.ui.Info("Synced %d packages; %d details from %s.", count, changes, a.system)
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
// owns: every installable package's line, from the package manager where
// it has an Indexer, else its name alone, with its popularity. Whether a
// package is behind upstream comes from Repology with upstream, else from
// the index before, so that pacman's hook stays off the network.
func (a *app) writeIndex(root string, upstream bool) {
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
	cat := a.catalogTable()
	if cat == nil {
		cat = &output.Table{}
	}
	behind := map[string]bool{}
	if upstream {
		behind = a.behindUpstream(*cat)
	} else {
		index.Read(root).Each(func(line []byte) {
			if bytes.Contains(index.Field(line, index.Outdated), []byte("upstream")) {
				behind[string(index.Field(line, index.Name))] = true
			}
		})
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
	fields := popularity.Fields(a.system, *cat, names, behind, homepages,
		popularity.Read(cache.Popularity(root)))
	files := packageFiles(*cat, a.system)
	for _, row := range rows {
		copy(row[index.ArchInstalls:], fields[row[index.Name]])
		if f, ok := files[row[index.Name]]; ok {
			row[index.ID], row[index.Category], row[index.Tags] = f[0], f[1], f[2]
			row[index.Loc], row[index.Language] = f[3], f[4]
			if row[index.Rank] == "" {
				row[index.Rank] = f[5]
			}
		}
	}
	if err := index.Write(root, rows, dbs, begun); err != nil {
		a.ui.Info("Cannot write the package index.")
		return
	}
	removeObsolete(root)
	if upstream {
		a.ui.Info("Indexed %d packages.", len(names))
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
// every popularity.AURHours, as search reads it, readable by everyone.
func (a *app) syncPopularity(root string, force bool) {
	dir := cache.Popularity(root)
	if failed := popularity.New().Refresh(dir, force); len(failed) > 0 {
		a.ui.Info("Keeping the last popularity of: %s.", strings.Join(failed, " "))
	}
	readable(dir)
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
