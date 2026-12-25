package main

import (
	"math"
	"strconv"
	"strings"
)

// sizeBytes returns a size, such as "4284.55 KiB", "5388KB", "12 MB", or a
// count of bytes, in bytes; "" for no size, or one it cannot read.
func sizeBytes(size string) string {
	size = strings.TrimSpace(size)
	end := 0
	for end < len(size) && (size[end] >= '0' && size[end] <= '9' || size[end] == '.') {
		end++
	}
	number, err := strconv.ParseFloat(size[:end], 64)
	if err != nil {
		return ""
	}
	switch unit := strings.ToUpper(strings.TrimSpace(size[end:])); {
	case strings.HasPrefix(unit, "K"):
		number *= 1 << 10
	case strings.HasPrefix(unit, "M"):
		number *= 1 << 20
	case strings.HasPrefix(unit, "G"):
		number *= 1 << 30
	case unit != "" && unit != "B":
		return ""
	}
	return strconv.FormatInt(int64(math.Round(number)), 10)
}
