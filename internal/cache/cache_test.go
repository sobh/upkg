package cache

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestWritable(t *testing.T) {
	root := t.TempDir()
	if !Writable(root, filepath.Join(root, "names"), false) {
		t.Error("own cache not writable")
	}
	missing := filepath.Join(root, "missing")
	if Writable(missing, filepath.Join(missing, "names"), false) {
		t.Error("a missing default cache was made")
	}
	if !Writable(missing, filepath.Join(missing, "names"), true) {
		t.Error("a missing UPKG_CACHE was not made")
	}
	if os.Getuid() != 0 && Writable("/", "/tmp", false) {
		t.Error("a cache owned by root is writable")
	}
}

func TestFreshAndWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "answer")
	if Fresh(file, 7) {
		t.Error("missing file fresh")
	}
	if err := Write(file, []byte("x\n")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
	if !Fresh(file, 7) {
		t.Error("new file not fresh")
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	os.Chtimes(file, old, old)
	if Fresh(file, 7) {
		t.Error("old file fresh")
	}
}

func TestRecent(t *testing.T) {
	stamp := filepath.Join(t.TempDir(), "stamp")
	if Recent(stamp, 1) {
		t.Error("a missing file is recent")
	}
	os.WriteFile(stamp, nil, 0o644)
	if !Recent(stamp, 1) {
		t.Error("an empty stamp written now is not recent")
	}
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(stamp, old, old)
	if Recent(stamp, 1) {
		t.Error("a stamp two days old is recent")
	}
}

// Migrate makes sources/ readable by everyone, and moves an older
// version's popularity/ into it, not over a newer one.
func TestMigrate(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "popularity"), 0o755)
	os.WriteFile(filepath.Join(root, "popularity", "aur.tsv"), []byte("x\n"), 0o644)
	old := syscall.Umask(0o077)
	Migrate(root)
	syscall.Umask(old)
	if info, err := os.Stat(filepath.Join(root, "sources")); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("sources/: %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(Popularity(root), "aur.tsv")); err != nil {
		t.Error("popularity/ was not moved")
	}
	newer := t.TempDir()
	os.MkdirAll(filepath.Join(newer, "popularity"), 0o755)
	os.MkdirAll(Popularity(newer), 0o755)
	Migrate(newer)
	if _, err := os.Stat(filepath.Join(newer, "popularity")); err != nil {
		t.Error("popularity/ moved over the newer one")
	}
}
