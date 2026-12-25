// Package term finds what the terminal can do, from the environment: how
// many colors it shows, whether it takes UTF-8, and which program it is.
// What it cannot do caps what the settings ask for; the rest is a guess the
// settings may correct.
package term

import (
	"strings"

	"github.com/sobh/upkg/internal/color"
)

// Facts are what upkg knows of the terminal.
type Facts struct {
	Term, ColorTerm string
	Program         string      // TERM_PROGRAM, else from TERM, or ""
	Depth           color.Depth // the colors it shows, as far as upkg can tell
	Max             color.Depth // the most it can show: less only where that is known
	UTF8            bool
	// Why says what Depth comes from, for upkg config terminal.
	Why string
}

// truecolorTerms are TERMs of terminals that show 24-bit colors without
// saying so in COLORTERM.
var truecolorTerms = []string{"foot", "xterm-kitty", "xterm-ghostty", "wezterm", "alacritty", "contour", "xterm-direct"}

// Detect finds the facts from the environment.
func Detect(env map[string]string) Facts {
	f := Facts{Term: env["TERM"], ColorTerm: env["COLORTERM"], Max: color.TrueColor, UTF8: UTF8Locale(env)}
	f.Program = env["TERM_PROGRAM"]
	if f.Program == "" {
		switch {
		case strings.Contains(f.Term, "ghostty"):
			f.Program = "ghostty"
		case strings.Contains(f.Term, "kitty"):
			f.Program = "kitty"
		case strings.HasPrefix(f.Term, "foot"):
			f.Program = "foot"
		case f.Term == "linux":
			f.Program = "linux console"
		}
	}
	term := f.Term
	switch {
	case term == "" || term == "dumb":
		f.Depth, f.Max, f.Why = color.None, color.None, "TERM is "+quoted(term)
	case env["NO_COLOR"] != "":
		// No colors, as no-color.org asks, but bold, dim, italic, and
		// underline, which it leaves alone.
		f.Depth, f.Max, f.Why = color.Mono, color.Mono, "NO_COLOR is set"
	case term == "linux" || strings.HasPrefix(term, "vt"):
		f.Depth, f.Max, f.Why = color.Basic, color.Basic, "TERM is "+term
	case f.ColorTerm == "truecolor" || f.ColorTerm == "24bit":
		f.Depth, f.Why = color.TrueColor, "COLORTERM is "+f.ColorTerm
	case strings.HasSuffix(term, "-direct") || contains(truecolorTerms, term):
		f.Depth, f.Why = color.TrueColor, "TERM is "+term
	case strings.Contains(term, "256color"):
		f.Depth, f.Why = color.Palette, "TERM is "+term
	default:
		f.Depth, f.Why = color.Palette, "TERM is "+term+", which most terminals show 256 colors for"
	}
	return f
}

// UTF8Locale reports whether the locale's characters are UTF-8.
func UTF8Locale(env map[string]string) bool {
	locale := env["LC_ALL"]
	if locale == "" {
		locale = env["LC_CTYPE"]
	}
	if locale == "" {
		locale = env["LANG"]
	}
	locale = strings.ToLower(locale)
	return strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")
}

func quoted(s string) string {
	if s == "" {
		return "unset"
	}
	return s
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
