package app

import "testing"

func TestVersionLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{{"0.1.2", "0.1.3", true}, {"0.1.2", "v0.1.2", false}, {"0.1.9", "0.1.10", true}, {"0.2.0", "0.1.9", false}, {"0.1.2", "0.1.2.1", true}, {"1.0", "0.9.9", false}}
	for _, c := range cases {
		if got := versionLess(c.a, c.b); got != c.want {
			t.Errorf("versionLess(%q,%q)=%v", c.a, c.b, got)
		}
	}
}
