package term

import (
	"testing"

	"github.com/sobh/upkg/internal/color"
)

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		env        map[string]string
		depth, max color.Depth
		program    string
	}{
		{map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, color.TrueColor, color.TrueColor, ""},
		{map[string]string{"TERM": "foot"}, color.TrueColor, color.TrueColor, "foot"},
		{map[string]string{"TERM": "xterm-ghostty"}, color.TrueColor, color.TrueColor, "ghostty"},
		{map[string]string{"TERM": "tmux-256color", "TERM_PROGRAM": "tmux"}, color.Palette, color.TrueColor, "tmux"},
		{map[string]string{"TERM": "xterm"}, color.Palette, color.TrueColor, ""},
		{map[string]string{"TERM": "linux"}, color.Basic, color.Basic, "linux console"},
		{map[string]string{"TERM": "dumb"}, color.None, color.None, ""},
		{map[string]string{}, color.None, color.None, ""},
		{map[string]string{"TERM": "foot", "NO_COLOR": "1"}, color.Mono, color.Mono, "foot"},
		{map[string]string{"TERM": "dumb", "NO_COLOR": "1"}, color.None, color.None, ""},
	} {
		f := Detect(c.env)
		if f.Depth != c.depth || f.Max != c.max || f.Program != c.program {
			t.Errorf("%v: depth %s, max %s, program %q; want %s, %s, %q", c.env, f.Depth, f.Max, f.Program, c.depth, c.max, c.program)
		}
	}
	if f := Detect(map[string]string{"TERM": "foot", "LANG": "en_US.UTF-8"}); !f.UTF8 {
		t.Error("UTF-8 locale")
	}
	if f := Detect(map[string]string{"TERM": "foot", "LANG": "C", "LC_ALL": ""}); f.UTF8 {
		t.Error("C locale")
	}
}
