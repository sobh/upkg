package main

import "testing"

func TestSizeBytes(t *testing.T) {
	for _, test := range []struct{ size, want string }{
		{"6.91 MiB", "7245660"}, {"4284.55 KiB", "4387379"}, {"5388KB", "5517312"},
		{"1.5 GiB", "1610612736"}, {"12 MB", "12582912"}, {"512", "512"}, {"512 B", "512"},
		{"0.00 MiB", "0"}, {"", ""}, {"big", ""}, {"3 parsecs", ""},
	} {
		if got := sizeBytes(test.size); got != test.want {
			t.Errorf("sizeBytes(%q) = %q; want %q", test.size, got, test.want)
		}
	}
}
