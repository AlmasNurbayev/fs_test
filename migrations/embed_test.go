package migrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestLatest(t *testing.T) {
	v, err := Latest()
	if err != nil {
		t.Fatal(err)
	}
	if v < 1 {
		t.Fatalf("Latest() = %d, ожидалось ≥ 1", v)
	}
}

// У каждой миграции есть пара up/down (NFR-M-2).
func TestUpDownPairs(t *testing.T) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	for name := range names {
		if base, ok := strings.CutSuffix(name, ".up.sql"); ok && !names[base+".down.sql"] {
			t.Errorf("нет %s.down.sql", base)
		}
		if base, ok := strings.CutSuffix(name, ".down.sql"); ok && !names[base+".up.sql"] {
			t.Errorf("нет %s.up.sql", base)
		}
	}
}
