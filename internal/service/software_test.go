package service

import "testing"

// Подпись версии ПО: релиз 0 не показывается (FR-PT-7, решение 71).
func TestVersionLabel(t *testing.T) {
	for _, c := range []struct {
		major, minor, release int
		want                  string
	}{
		{3, 1, 0, "3.1"},
		{3, 1, 25, "3.1.25"},
		{3, 10, 0, "3.10"},
		{0, 0, 9, "0.0.9"},
	} {
		if got := VersionLabel(c.major, c.minor, c.release); got != c.want {
			t.Errorf("VersionLabel(%d, %d, %d) = %q, want %q", c.major, c.minor, c.release, got, c.want)
		}
	}
}
