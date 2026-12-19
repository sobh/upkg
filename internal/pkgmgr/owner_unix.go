//go:build unix

package pkgmgr

import (
	"os"
	"syscall"
)

// ownedByMe reports whether this user owns a file.
func ownedByMe(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}
