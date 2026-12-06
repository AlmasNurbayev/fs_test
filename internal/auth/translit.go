package auth

import (
	"strconv"
	"strings"
	"unicode"
)

// translit — русские и казахские буквы латиницей для логинов (FR-CL-7).
var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z",
	'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r",
	'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	'ә': "a", 'ғ': "g", 'қ': "q", 'ң': "n", 'ө': "o", 'ұ': "u", 'ү': "u", 'һ': "h", 'і': "i",
}

func latin(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		default:
			b.WriteString(translit[r])
		}
	}
	return b.String()
}

// LoginBase — основа логина по ФИО (FR-CL-7): фамилия и инициалы латиницей,
// «Иванов Иван Иванович» → «ivanov.ii». Если латиницей ничего не вышло — «user».
// Уникальность (числовой суффикс) обеспечивает UniqueLogin.
func LoginBase(fullName string) string {
	parts := strings.Fields(fullName)
	var surname, initials string
	for i, p := range parts {
		l := latin(p)
		if l == "" {
			continue
		}
		if surname == "" {
			surname = l
		} else if i > 0 {
			initials += l[:1]
		}
	}
	if len(surname) > 40 {
		surname = surname[:40]
	}
	base := surname
	if initials != "" {
		base += "." + initials
	}
	if len(base) < 3 {
		base = "user" + base
	}
	return base
}

// UniqueLogin — первый свободный логин из base, base2, base3… без учёта регистра.
// taken — уже занятые логины в нижнем регистре.
func UniqueLogin(base string, taken map[string]bool) string {
	login := base
	for n := 2; taken[strings.ToLower(login)]; n++ {
		login = base + strconv.Itoa(n)
	}
	return login
}
