// Package cache holds the rules of upkg's cache: who may write it, and
// how long an answer stays fresh.
package cache

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Default is the system-wide cache, owned by the user that syncs the
// catalog.
const Default = "/var/cache/upkg"

// Writable reports whether this user may write to a directory of the
// cache, making it when missing. Only the cache's owner writes to it:
// others read it, and root never writes to a cache another user owns, so
// that the owner can still replace every file in it. A cache that does not
// exist is made only when it was set with UPKG_CACHE.
func Writable(root, dir string, override bool) bool {
	info, err := os.Stat(root)
	switch {
	case err == nil:
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || int(stat.Uid) != os.Getuid() {
			return false
		}
	case !override:
		return false
	}
	if os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	probe, err := os.CreateTemp(dir, ".write")
	if err != nil {
		return false
	}
	probe.Close()
	os.Remove(probe.Name())
	return true
}

// Fresh reports whether a file is there, not empty, and younger than a
// number of days.
func Fresh(file string, days int) bool {
	info, err := os.Stat(file)
	return err == nil && info.Size() > 0 &&
		time.Since(info.ModTime()) < time.Duration(days)*24*time.Hour
}

// Recent reports whether a file, such as an empty stamp, changed within
// days.
func Recent(file string, days int) bool {
	info, err := os.Stat(file)
	return err == nil && time.Since(info.ModTime()) < time.Duration(days)*24*time.Hour
}

// Write writes a file through a temporary one, readable by everyone
// whatever the umask, so that a reader never sees half of it.
func Write(file string, data []byte) error {
	part := file + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return err
	}
	if err := os.Chmod(part, 0o644); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, file)
}

// Dir returns a directory of the cache.
func Dir(root, name string) string { return filepath.Join(root, name) }

// Packages returns the directory of the synced package files in a cache.
func Packages(root string) string { return filepath.Join(root, "sources", "packages") }

// Popularity returns the directory of the popularity tables in a cache.
func Popularity(root string) string { return filepath.Join(root, "sources", "popularity") }

// Migrate makes sources/, readable by everyone whatever the umask, and
// moves what an older version kept in a cache where it is kept now:
// catalog/ to sources/packages/, and popularity/ to sources/popularity/,
// unless they are there already.
func Migrate(root string) {
	sources := filepath.Join(root, "sources")
	if os.MkdirAll(sources, 0o755) != nil || os.Chmod(sources, 0o755) != nil {
		return
	}
	for old, now := range map[string]string{"catalog": Packages(root), "popularity": Popularity(root)} {
		old = filepath.Join(root, old)
		if _, err := os.Stat(now); err == nil {
			continue
		}
		if _, err := os.Stat(old); err == nil {
			os.Rename(old, now)
		}
	}
}
