// Package color reads styles written as words, such as "bold #c678dd" or
// "dim", and writes them as SGR codes for a terminal's color depth, the
// colors it cannot show turned into the nearest it can.
//
// A style's words are attributes, bold, dim, italic, and underline; colors,
// the 16 named ones (red, bright-blue), color0 to color255 of the 256-color
// palette, and #rrggbb or #rgb; and bg, which makes the next color the
// background. A value of digits and semicolons alone is an SGR code, used
// as it is. A theme adds names: its palette's colors, and its roles, styles
// a word stands for, such as accent or warn.
package color

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Depth is how many colors a terminal shows.
type Depth int

const (
	None Depth = iota
	Basic
	Palette
	TrueColor
)

// Depths are the depths by name, as style.color takes them.
var Depths = map[string]Depth{"off": None, "16": Basic, "256": Palette, "truecolor": TrueColor}

func (d Depth) String() string {
	return [...]string{"off", "16", "256", "truecolor"}[d]
}

// kind is how a color is given.
type kind int

const (
	unset   kind = iota
	named        // 0 to 15, the terminal's own colors
	indexed      // 16 to 255 of the 256-color palette
	rgb
)

// Color is a foreground's or background's color.
type Color struct {
	kind    kind
	n       int // named and indexed
	r, g, b uint8
}

// Style is a parsed style: attributes and colors, or an SGR code as it is.
type Style struct {
	Bold, Dim, Italic, Underline bool
	FG, BG                       Color
	raw                          *string
}

var names = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

var (
	sgrCode = regexp.MustCompile(`^[0-9;]*$`)
	hex     = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	index   = regexp.MustCompile(`^colou?r([0-9]{1,3})$`)
)

// Names are the words a theme adds: colors by name, and styles by name,
// whose words a style takes on.
type Names struct {
	Colors map[string]Color
	Styles map[string]Style
}

// Parse reads a style; an error names the word it cannot read.
func Parse(spec string) (Style, error) { return ParseNames(spec, Names{}) }

// ParseNames reads a style whose words may be names: a style's name takes
// on its attributes and colors, its foreground as the background after bg.
func ParseNames(spec string, names Names) (Style, error) {
	var s Style
	if sgrCode.MatchString(spec) {
		s.raw = &spec
		return s, nil
	}
	background := false
	for _, word := range strings.Fields(strings.ToLower(spec)) {
		switch word {
		case "bold":
			s.Bold = true
			continue
		case "dim":
			s.Dim = true
			continue
		case "italic":
			s.Italic = true
			continue
		case "underline":
			s.Underline = true
			continue
		case "bg":
			if background {
				return s, fmt.Errorf("bg twice: %q", spec)
			}
			background = true
			continue
		}
		if named, ok := names.Styles[word]; ok && named.raw == nil {
			s.Bold, s.Dim = s.Bold || named.Bold, s.Dim || named.Dim
			s.Italic, s.Underline = s.Italic || named.Italic, s.Underline || named.Underline
			if background {
				if named.FG.kind != unset {
					s.BG = named.FG
				} else {
					s.BG = named.BG
				}
				background = false
				continue
			}
			if named.FG.kind != unset {
				s.FG = named.FG
			}
			if named.BG.kind != unset {
				s.BG = named.BG
			}
			continue
		}
		c, ok := names.Colors[word]
		if !ok {
			c, ok = parseColor(word)
		}
		if !ok {
			return s, fmt.Errorf("not a color, an attribute, or a name: %s", word)
		}
		target := &s.FG
		if background {
			target, background = &s.BG, false
		}
		if target.kind != unset {
			return s, fmt.Errorf("two colors for one place: %q", spec)
		}
		*target = c
	}
	if background {
		return s, fmt.Errorf("bg without a color: %q", spec)
	}
	return s, nil
}

// parseColor reads a color's word.
func parseColor(word string) (Color, bool) {
	bright := strings.HasPrefix(word, "bright-")
	base := strings.TrimPrefix(word, "bright-")
	if base == "gray" || base == "grey" {
		return Color{kind: named, n: 8}, !bright
	}
	for i, name := range names {
		if base == name {
			if bright {
				i += 8
			}
			return Color{kind: named, n: i}, true
		}
	}
	if m := index.FindStringSubmatch(word); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n > 255 {
			return Color{}, false
		}
		if n < 16 {
			return Color{kind: named, n: n}, true
		}
		return Color{kind: indexed, n: n}, true
	}
	if hex.MatchString(word) {
		h := word[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		v, _ := strconv.ParseUint(h, 16, 32)
		return Color{kind: rgb, r: uint8(v >> 16), g: uint8(v >> 8), b: uint8(v)}, true
	}
	return Color{}, false
}

// ParseColor reads a color's word, for a theme's palette.
func ParseColor(word string) (Color, bool) { return parseColor(strings.ToLower(word)) }

// Attributes are a style table's boolean keys, in the order its words are
// written.
var Attributes = []string{"bold", "dim", "italic", "underline"}

// IsTable reports a TOML table that is a style: its keys all fg, bg, or an
// attribute.
func IsTable(table map[string]any) bool {
	for key := range table {
		if key != "fg" && key != "bg" && !slices.Contains(Attributes, key) {
			return false
		}
	}
	return len(table) > 0
}

// FromTable writes a style table as its words: { fg = "red", bold = true }
// as "bold red".
func FromTable(table map[string]any) (string, error) {
	var words []string
	for _, attribute := range Attributes {
		if value, ok := table[attribute]; ok {
			on, isBool := value.(bool)
			if !isBool {
				return "", fmt.Errorf("%s: not true or false: %v", attribute, value)
			}
			if on {
				words = append(words, attribute)
			}
		}
	}
	for _, place := range []string{"fg", "bg"} {
		if value, ok := table[place]; ok {
			c, isString := value.(string)
			if !isString || strings.ContainsAny(c, " \t") || c == "" {
				return "", fmt.Errorf("%s: not a color: %v", place, value)
			}
			if place == "bg" {
				words = append(words, "bg")
			}
			words = append(words, c)
		}
	}
	return strings.Join(words, " "), nil
}

// SGR returns the style's SGR code for a depth: "" for none, or for a style
// of nothing; an SGR code given as it is stays so.
func (s Style) SGR(depth Depth) string {
	if s.raw != nil {
		return *s.raw
	}
	if depth == None {
		return ""
	}
	var codes []string
	for _, a := range []struct {
		on   bool
		code string
	}{{s.Bold, "1"}, {s.Dim, "2"}, {s.Italic, "3"}, {s.Underline, "4"}} {
		if a.on {
			codes = append(codes, a.code)
		}
	}
	if code := s.FG.sgr(depth, false); code != "" {
		codes = append(codes, code)
	}
	if code := s.BG.sgr(depth, true); code != "" {
		codes = append(codes, code)
	}
	return strings.Join(codes, ";")
}

// sgr returns a color's code for a depth, turning it into the nearest the
// depth has.
func (c Color) sgr(depth Depth, background bool) string {
	c = c.at(depth)
	switch c.kind {
	case named:
		base := 30
		if background {
			base = 40
		}
		if c.n >= 8 {
			return strconv.Itoa(base + 60 + c.n - 8)
		}
		return strconv.Itoa(base + c.n)
	case indexed:
		return fmt.Sprintf("%d;5;%d", map[bool]int{false: 38, true: 48}[background], c.n)
	case rgb:
		return fmt.Sprintf("%d;2;%d;%d;%d", map[bool]int{false: 38, true: 48}[background], c.r, c.g, c.b)
	}
	return ""
}

// at returns the color as a depth can show it: an RGB color as the nearest
// of the palette's, past its first 16, which terminals change, on 256; and
// any color as the nearest of the 16 on 16.
func (c Color) at(depth Depth) Color {
	switch {
	case c.kind == rgb && depth == Palette:
		return Color{kind: indexed, n: nearest(c.r, c.g, c.b, 16, 256)}
	case (c.kind == rgb || c.kind == indexed) && depth == Basic:
		r, g, b := c.r, c.g, c.b
		if c.kind == indexed {
			r, g, b = paletteRGB(c.n)
		}
		return Color{kind: named, n: nearest(r, g, b, 0, 16)}
	}
	return c
}

// nearest returns the entry of the palette, from first to before last,
// that looks the closest to a color: by distance in OKLab, where distance
// follows how different colors look.
func nearest(r, g, b uint8, first, last int) int {
	l, a, bb := oklab(r, g, b)
	best, distance := first, math.Inf(1)
	for n := first; n < last; n++ {
		pl, pa, pb := oklab(paletteRGB(n))
		if d := (l-pl)*(l-pl) + (a-pa)*(a-pa) + (bb-pb)*(bb-pb); d < distance {
			best, distance = n, d
		}
	}
	return best
}

// basic are xterm's 16 colors, as most terminals show them by default.
var basic = [16][3]uint8{
	{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
	{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
}

// paletteRGB returns a 256-color palette entry's color: the 16, the 6×6×6
// cube, and the 24 grays.
func paletteRGB(n int) (uint8, uint8, uint8) {
	switch {
	case n < 16:
		c := basic[n]
		return c[0], c[1], c[2]
	case n < 232:
		levels := [6]uint8{0, 95, 135, 175, 215, 255}
		n -= 16
		return levels[n/36], levels[n/6%6], levels[n%6]
	}
	gray := uint8(8 + 10*(n-232))
	return gray, gray, gray
}

// oklab converts an sRGB color to OKLab.
func oklab(r, g, b uint8) (float64, float64, float64) {
	linear := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	lr, lg, lb := linear(r), linear(g), linear(b)
	l := math.Cbrt(0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb)
	m := math.Cbrt(0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb)
	s := math.Cbrt(0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb)
	return 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s
}

// rgb returns a color's red, green, and blue: a named one's as most
// terminals show it; false for none.
func (c Color) rgb() (uint8, uint8, uint8, bool) {
	switch c.kind {
	case named, indexed:
		r, g, b := paletteRGB(c.n)
		return r, g, b, true
	case rgb:
		return c.r, c.g, c.b, true
	}
	return 0, 0, 0, false
}

// Ramp returns n SGR codes, for a depth, from low's style to high's: the
// ends as they are, and between them foregrounds mixed in OKLab, where
// equal steps look equal; nil when either has no foreground, or for none.
func Ramp(low, high Style, n int, depth Depth) []string {
	lr, lg, lb, lowSet := low.FG.rgb()
	hr, hg, hb, highSet := high.FG.rgb()
	if depth == None || !lowSet || !highSet || low.raw != nil || high.raw != nil || n < 2 {
		return nil
	}
	l1, a1, b1 := oklab(lr, lg, lb)
	l2, a2, b2 := oklab(hr, hg, hb)
	codes := make([]string, n)
	codes[0], codes[n-1] = low.SGR(depth), high.SGR(depth)
	for i := 1; i < n-1; i++ {
		t := float64(i) / float64(n-1)
		r, g, b := srgb(l1+(l2-l1)*t, a1+(a2-a1)*t, b1+(b2-b1)*t)
		codes[i] = Style{FG: Color{kind: rgb, r: r, g: g, b: b}}.SGR(depth)
	}
	return codes
}

// srgb converts an OKLab color to sRGB, clipping what sRGB cannot show.
func srgb(l, a, b float64) (uint8, uint8, uint8) {
	cube := func(v float64) float64 { return v * v * v }
	lc := cube(l + 0.3963377774*a + 0.2158037573*b)
	mc := cube(l - 0.1055613458*a - 0.0638541728*b)
	sc := cube(l - 0.0894841775*a - 1.2914855480*b)
	gamma := func(c float64) uint8 {
		if c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		return uint8(math.Round(255 * math.Max(0, math.Min(1, c))))
	}
	return gamma(4.0767416621*lc - 3.3077115913*mc + 0.2309699292*sc),
		gamma(-1.2684380046*lc + 2.6097574011*mc - 0.3413193965*sc),
		gamma(-0.0041960863*lc - 0.7034186147*mc + 1.7076147010*sc)
}
