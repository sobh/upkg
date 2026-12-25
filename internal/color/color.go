// Package color reads styles written as tables, such as
// { fg = "#c678dd", bold = true }, and writes them as SGR codes for a
// terminal's color depth, the colors it cannot show turned into the nearest
// it can.
//
// A style's keys are fg and bg, colors, and bold, dim, italic, and
// underline. A color is one of the 16 named ones (red, bright-blue),
// color0 to color255 of the 256-color palette, or #rrggbb or #rgb; or a
// name a theme adds: its palette's colors, and its roles, styles such as
// accent or warn.
package color

import (
	"encoding/json"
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
	None Depth = iota // no styles at all
	Mono              // attributes, bold and the rest, but no colors
	Basic
	Palette
	TrueColor
)

// Depths are the depths by name, as style.color takes them.
var Depths = map[string]Depth{"off": None, "mono": Mono, "16": Basic, "256": Palette, "truecolor": TrueColor}

func (d Depth) String() string {
	return [...]string{"off", "mono", "16", "256", "truecolor"}[d]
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

// Style is a resolved style: attributes and colors.
type Style struct {
	Bold, Dim, Italic, Underline bool
	Foreground, Background       Color
}

var names = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

var (
	hex   = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	index = regexp.MustCompile(`^colou?r([0-9]{1,3})$`)
)

// Names are the names a theme adds: colors by name, its palette, and styles
// by name, its roles.
type Names struct {
	Colors map[string]Color
	Styles map[string]Style
}

// Spec is a style as config.toml and themes write it, a table: its colors
// by name, not yet resolved, and its attributes. An empty one is no style.
type Spec struct {
	Foreground string `toml:"fg" json:"fg,omitempty"`
	Background string `toml:"bg" json:"bg,omitempty"`
	Bold       bool   `toml:"bold" json:"bold,omitempty"`
	Dim        bool   `toml:"dim" json:"dim,omitempty"`
	Italic     bool   `toml:"italic" json:"italic,omitempty"`
	Underline  bool   `toml:"underline" json:"underline,omitempty"`
}

// SpecKeys are a style table's keys, in the order config writes them.
var SpecKeys = []string{"fg", "bg", "bold", "dim", "italic", "underline"}

// IsSpec reports whether a TOML table is a style: its keys all a style's;
// an empty one is too, no style.
func IsSpec(table map[string]any) bool {
	for key := range table {
		if !slices.Contains(SpecKeys, key) {
			return false
		}
	}
	return true
}

// Decode reads a style table, as TOML decodes it: fg and bg strings, the
// attributes true or false.
func Decode(table map[string]any) (Spec, error) {
	var s Spec
	for _, key := range sortedKeys(table) {
		value := table[key]
		switch key {
		case "fg", "bg":
			name, ok := value.(string)
			if !ok || name == "" || strings.ContainsAny(name, " \t") {
				return s, fmt.Errorf("%s: not a color: %v", key, value)
			}
			if key == "fg" {
				s.Foreground = name
			} else {
				s.Background = name
			}
		case "bold", "dim", "italic", "underline":
			on, ok := value.(bool)
			if !ok {
				return s, fmt.Errorf("%s: not true or false: %v", key, value)
			}
			switch key {
			case "bold":
				s.Bold = on
			case "dim":
				s.Dim = on
			case "italic":
				s.Italic = on
			case "underline":
				s.Underline = on
			}
		default:
			return s, fmt.Errorf("unknown key: %s (%s)", key, strings.Join(SpecKeys, ", "))
		}
	}
	return s, nil
}

// Encode writes a style as text, to keep among settings, which are text;
// DecodeText reads it back.
func (s Spec) Encode() string {
	data, _ := json.Marshal(s)
	return string(data)
}

// DecodeText reads a style Encode wrote.
func DecodeText(text string) (Spec, error) {
	var s Spec
	err := json.Unmarshal([]byte(text), &s)
	return s, err
}

// Resolve turns a style's names into colors: a role, which gives its
// attributes and colors, as the background its foreground; a palette's
// color; else a color's own name: the 16 (red, bright-blue, gray),
// color0 to color255, or #rrggbb and #rgb.
func (s Spec) Resolve(names Names) (Style, error) {
	style := Style{Bold: s.Bold, Dim: s.Dim, Italic: s.Italic, Underline: s.Underline}
	for _, place := range []struct {
		key, name  string
		background bool
	}{{"fg", s.Foreground, false}, {"bg", s.Background, true}} {
		if place.name == "" {
			continue
		}
		name := strings.ToLower(place.name)
		if role, ok := names.Styles[name]; ok {
			style.Bold, style.Dim = style.Bold || role.Bold, style.Dim || role.Dim
			style.Italic, style.Underline = style.Italic || role.Italic, style.Underline || role.Underline
			switch {
			case place.background && role.Foreground.kind != unset:
				style.Background = role.Foreground
			case place.background:
				style.Background = role.Background
			default:
				if role.Foreground.kind != unset {
					style.Foreground = role.Foreground
				}
				if role.Background.kind != unset && s.Background == "" {
					style.Background = role.Background
				}
			}
			continue
		}
		c, ok := names.Colors[name]
		if !ok {
			c, ok = parseColor(name)
		}
		if !ok {
			return style, fmt.Errorf("%s: not a color, a role, or a palette's: %s", place.key, place.name)
		}
		if place.background {
			style.Background = c
		} else {
			style.Foreground = c
		}
	}
	return style, nil
}

func sortedKeys(table map[string]any) []string {
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// parseColor reads a color's name.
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

// ParseColor reads a color's name, for a theme's palette.
func ParseColor(word string) (Color, bool) { return parseColor(strings.ToLower(word)) }

// SGR returns the style's SGR code for a depth: "" for none, or for a style
// of nothing.
func (s Style) SGR(depth Depth) string {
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
	if code := s.Foreground.sgr(depth, false); code != "" {
		codes = append(codes, code)
	}
	if code := s.Background.sgr(depth, true); code != "" {
		codes = append(codes, code)
	}
	return strings.Join(codes, ";")
}

// sgr returns a color's code for a depth, turning it into the nearest the
// depth has; none below 16 colors.
func (c Color) sgr(depth Depth, background bool) string {
	if depth < Basic {
		return ""
	}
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
	lr, lg, lb, lowSet := low.Foreground.rgb()
	hr, hg, hb, highSet := high.Foreground.rgb()
	if depth < Basic || !lowSet || !highSet || n < 2 {
		return nil
	}
	l1, a1, b1 := oklab(lr, lg, lb)
	l2, a2, b2 := oklab(hr, hg, hb)
	codes := make([]string, n)
	codes[0], codes[n-1] = low.SGR(depth), high.SGR(depth)
	for i := 1; i < n-1; i++ {
		t := float64(i) / float64(n-1)
		r, g, b := srgb(l1+(l2-l1)*t, a1+(a2-a1)*t, b1+(b2-b1)*t)
		codes[i] = Style{Foreground: Color{kind: rgb, r: r, g: g, b: b}}.SGR(depth)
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
