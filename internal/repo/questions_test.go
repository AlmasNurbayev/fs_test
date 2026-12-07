package repo

import "testing"

func TestPrefixQuery(t *testing.T) {
	for in, want := range map[string]string{
		"отпуск":               "'отпуск':*",
		"  расчёт  отпускных ": "'расчёт':* & 'отпускных':*",
		"ЗУП 3.1":              "'ЗУП':* & '3.1':*",
		// Кавычки и обратные косые из ввода не выходят за пределы слова.
		`a' | !b\`: "'a':* & '|':* & '!b':*",
		`' \`:      "",
	} {
		if got := prefixQuery(in); got != want {
			t.Errorf("prefixQuery(%q) = %q, ждали %q", in, got, want)
		}
	}
}
