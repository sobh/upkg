package pkgmgr

import (
	"strings"
	"testing"
)

func TestSplitPkgver(t *testing.T) {
	for pkgver, want := range map[string]string{
		"ripgrep-16.0.0_1":   "ripgrep|16.0.0_1",
		"bash-5.2.37":        "bash|5.2.37",
		"py3-foo-bar-1.2p0":  "py3-foo-bar|1.2p0",
		"vim-9.1.0-no_x11":   "vim|9.1.0-no_x11",
		"go-1.23.4":          "go|1.23.4",
		"nodash":             "nodash|",
		"name-version-alpha": "name-version|alpha",
		"qt6-3d-6.11.2_1":    "qt6-3d|6.11.2_1",
		"py3-a-2.0-python3":  "py3-a|2.0-python3",
	} {
		name, version := splitPkgver(pkgver)
		if got := name + "|" + version; got != want {
			t.Errorf("splitPkgver(%q) = %s, want %s", pkgver, got, want)
		}
	}
}

func TestFilesOf(t *testing.T) {
	records := filesOf("bash", "/.\n/usr/bin/bash\n/usr/bin/sh -> bash\npackage diverts others\n")
	var paths []string
	for _, r := range records {
		paths = append(paths, r[1])
	}
	if strings.Join(paths, " ") != "/usr/bin/bash /usr/bin/sh" {
		t.Errorf("paths = %v", paths)
	}
}

func TestWithoutVersion(t *testing.T) {
	got := withoutVersion([]string{"ripgrep-16.0.0_1", "font-misc-misc-1.1.3_1"})
	if strings.Join(got, " ") != "ripgrep font-misc-misc" {
		t.Errorf("got %v", got)
	}
}
