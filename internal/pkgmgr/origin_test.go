package pkgmgr

import "testing"

func TestOrigin(t *testing.T) {
	for _, c := range []struct{ system, repository, want string }{
		{"arch", "extra", Official}, {"arch", "core", Official}, {"arch", "aur", Community},
		{"arch", "local", Local}, {"arch", "", ""}, {"void", "current", ""},
	} {
		if got := Origin(c.system, c.repository); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.system, c.repository, got, c.want)
		}
	}
}
