package cache

import (
	"os"
	"path/filepath"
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
