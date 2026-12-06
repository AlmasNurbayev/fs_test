package httpapi

import (
	"net/http/httptest"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// NFR-P-5: сортировка только по полям из белого списка.
func TestQuerySort(t *testing.T) {
	cases := []struct {
		query   string
		want    repo.Sort
		wantErr bool
	}{
		{"", repo.Sort{Field: "name"}, false},
		{"sort=code", repo.Sort{Field: "code"}, false},
		{"sort=-created_at", repo.Sort{Field: "created_at", Desc: true}, false},
		{"sort=inn", repo.Sort{}, true},
		{"sort=-", repo.Sort{}, true},
		{"sort=name%3BDROP", repo.Sort{}, true},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/clients?"+c.query, nil)
		got, err := querySort(r, repo.ClientSorts, "name")
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%q: %+v, %v", c.query, got, err)
		}
	}
	if got := (repo.Sort{Field: "code", Desc: true}).SQL(repo.ClientSorts, "name"); got != "lower(c.code) DESC" {
		t.Errorf("SQL: %q", got)
	}
	if got := (repo.Sort{Field: "x"}).SQL(repo.ClientSorts, "name"); got != "lower(c.name) ASC" {
		t.Errorf("SQL по умолчанию: %q", got)
	}
}
