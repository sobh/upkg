//go:build !unix

package index

import "os"

// load reads a file whole.
func load(file string) ([]byte, error) { return os.ReadFile(file) }
