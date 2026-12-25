//go:build unix

package index

import (
	"os"
	"syscall"
)

// load maps a file into memory, read-only, so that finding a name reads
// only the pages it halves through, not the whole file; a rename that
// replaces the file leaves the mapping as it was. It is never unmapped:
// it lasts as long as upkg runs.
func load(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return nil, err
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return os.ReadFile(file)
	}
	return data, nil
}
