package ui

import (
	"errors"
	"os"
	"testing"

	"github.com/sobh/upkg/internal/config"
)

func terminal(stdout, stderr bool, width, height int) Terminal {
	return Terminal{
		IsTerminal: func(f *os.File) bool {
			if f == os.Stdout {
				return stdout
			}
			return stderr
		},
		Size: func() (int, int) { return width, height },
	}
}

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		option, setting string
		tty             bool
		want            string
	}{
		{"", "", true, Human}, {"", "", false, Text},
		{"", "json", true, JSON}, {"text", "json", true, Text},
	} {
		s := config.Settings{}
		if c.setting != "" {
			s["UPKG_OUTPUT"] = c.setting
		}
		u, err := Setup(c.option, s, nil, terminal(c.tty, false, 80, 24))
		if err != nil || u.Format != c.want {
			t.Errorf("%+v: %v, %v", c, u, err)
		}
	}
}

func TestProblems(t *testing.T) {
	for _, s := range []config.Settings{
		{"UPKG_OUTPUT": "yaml"}, {"UPKG_TABLE": "round"}, {"UPKG_SEARCH_ORDER": "middle"},
	} {
		_, err := Setup("", s, nil, terminal(true, false, 80, 24))
		var problem *Problem
		if !errors.As(err, &problem) || problem.Code != 1 {
			t.Errorf("%v: err = %v", s, err)
		}
	}
}

func TestStyle(t *testing.T) {
	s := config.Settings{"UPKG_COLORS": "name=1;36", "UPKG_LABELS": "installed=INSTALLED", "UPKG_ZEBRA": ""}
	u, err := Setup("", s, []string{"LANG=en_US.UTF-8", "TERM=alacritty", "COLUMNS=90"}, terminal(true, true, 120, 40))
	if err != nil {
		t.Fatal(err)
	}
	st := u.Style
	if !st.Box || !st.Unicode || st.Width != 90 || st.Height != 40 || !st.Links {
		t.Errorf("style = %+v", st)
	}
	if st.Colors["name"] != "1;36" || st.Colors["version"] != "36" {
		t.Errorf("colors: name %q, version %q", st.Colors["name"], st.Colors["version"])
	}
	if st.Labels["installed"] != "INSTALLED" || st.Labels["repository"] != "REPO" {
		t.Errorf("labels = %v", st.Labels)
	}
	if st.Zebra != "" || st.Head != "1;34" {
		t.Errorf("zebra %q, head %q", st.Zebra, st.Head)
	}
}

func TestNoColorAndConsole(t *testing.T) {
	u, _ := Setup("", config.Settings{"NO_COLOR": "1"}, []string{"TERM=linux"}, terminal(true, true, 80, 24))
	if u.Style.Colors != nil || u.Style.Links {
		t.Errorf("style = %+v", u.Style)
	}
	u, _ = Setup("", config.Settings{}, []string{"TERM=xterm"}, terminal(false, false, 0, 0))
	if u.Style.Colors != nil || u.Style.Links || u.Style.Width != 0 {
		t.Errorf("piped style = %+v", u.Style)
	}
}
