package auth

import "testing"

// FR-CL-7: логины по ФИО транслитерацией, при совпадении — числовой суффикс.
func TestLoginBase(t *testing.T) {
	cases := map[string]string{
		"Иванов Иван Иванович":        "ivanov.ii",
		"  Щукина   Юлия ":            "shchukina.y",
		"Әбдірахманов Қайрат Ұлықбек": "abdirakhmanov.qu",
		"Ли":          "userli",
		"Smith John":  "smith.j",
		"Подъячев Ёж": "podyachev.e",
		"12":          "user12",
		"!!!":         "user",
	}
	for in, want := range cases {
		got := LoginBase(in)
		if got != want {
			t.Errorf("LoginBase(%q) = %q, ожидалось %q", in, got, want)
		}
		if !loginOK(got) {
			t.Errorf("LoginBase(%q) = %q не подходит под формат логина", in, got)
		}
	}
	long := LoginBase("Ааааааааааааааааааааааааааааааааааааааааааааааааааааааа Б")
	if len(long) > 64 || !loginOK(long) {
		t.Errorf("длинная фамилия: %q", long)
	}
}

func TestUniqueLogin(t *testing.T) {
	taken := map[string]bool{"ivanov.ii": true, "ivanov.ii2": true}
	if got := UniqueLogin("ivanov.ii", taken); got != "ivanov.ii3" {
		t.Errorf("got %q", got)
	}
	if got := UniqueLogin("petrov.p", taken); got != "petrov.p" {
		t.Errorf("got %q", got)
	}
}

func loginOK(s string) bool {
	if len(s) < 3 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}
