package output

import (
	"fmt"
	"strconv"
	"strings"
)

// Readable returns a value as people read it in human output: lines of
// code, stars, and votes in thousands or millions, such as 56.9k for 56854;
// sizes in bytes in B, KiB, MiB, or GiB, such as 6.91 MiB for 7245660;
// versions without a -git commit, such as 0.10.10.462-1; other values as
// they are.
func Readable(field, value string) string {
	switch field {
	case "version":
		return withoutCommit(value)
	case "loc", "stars", "aur_votes":
		return thousands(value)
	case "size":
		return mebibytes(value)
	}
	return value
}

// mebibytes writes a count of bytes in the largest unit under which it is
// at least 1, as pacman does: 512 B, 4.63 KiB, 6.91 MiB, 1.20 GiB; other
// sizes, such as an older snapshot's 6.91 MiB, stay as they are.
func mebibytes(value string) string {
	if value == "" || strings.Trim(value, "0123456789") != "" {
		return value
	}
	count, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value
	}
	switch {
	case count >= 1<<30:
		return fmt.Sprintf("%.2f GiB", count/(1<<30))
	case count >= 1<<20:
		return fmt.Sprintf("%.2f MiB", count/(1<<20))
	case count >= 1<<10:
		return fmt.Sprintf("%.2f KiB", count/(1<<10))
	}
	return value + " B"
}

// thousands writes a count in thousands or millions; the limits are where
// rounding reaches the next unit, so 99999 is 100k, not 100.0k.
func thousands(value string) string {
	count, err := strconv.ParseFloat(value, 64)
	if err != nil || strings.ContainsAny(value, ".eE+-") {
		return value
	}
	switch {
	case count >= 999500:
		return fmt.Sprintf("%.1fM", count/1e6)
	case count >= 99950:
		return fmt.Sprintf("%.0fk", count/1e3)
	case count >= 1000:
		return fmt.Sprintf("%.1fk", count/1e3)
	}
	return value
}

// withoutCommit drops the parts of a version that are a commit: 7 or more
// hex digits, with a letter, after an optional g.
func withoutCommit(version string) string {
	release := ""
	if dash := strings.LastIndex(version, "-"); dash >= 0 {
		version, release = version[:dash], version[dash:]
	}
	var kept []string
	for _, part := range strings.Split(version, ".") {
		if isCommit(strings.TrimPrefix(part, "g")) {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, ".") + release
}

func isCommit(part string) bool {
	if len(part) < 7 {
		return false
	}
	letter := false
	for _, c := range part {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
			letter = true
		default:
			return false
		}
	}
	return letter
}
