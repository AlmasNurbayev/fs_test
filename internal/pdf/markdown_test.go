package pdf

import (
	"encoding/json"
	"testing"
)

func TestMarkdown(t *testing.T) {
	cases := map[string]string{
		"Простой текст":                             `[{"kind":"p","spans":[{"t":"Простой текст"}]}]`,
		"Строка 1\nстрока 2":                        `[{"kind":"p","spans":[{"t":"Строка 1 строка 2"}]}]`,
		"Строка 1  \nстрока 2":                      `[{"kind":"p","spans":[{"t":"Строка 1","br":true},{"t":"строка 2"}]}]`,
		"Какой **отпуск** *оплачивается*?":          `[{"kind":"p","spans":[{"t":"Какой "},{"t":"отпуск","b":true},{"t":" "},{"t":"оплачивается","i":true},{"t":"?"}]}]`,
		"Поле `Оклад` и snake_case_name":            `[{"kind":"p","spans":[{"t":"Поле "},{"t":"Оклад","c":true},{"t":" и snake_case_name"}]}]`,
		"2 * 3 = 6, незакрытый **жирный":            `[{"kind":"p","spans":[{"t":"2 * 3 = 6, незакрытый **жирный"}]}]`,
		"- один\n- два\n  продолжение\n\nАбзац":     `[{"kind":"ul","items":[[{"t":"один"}],[{"t":"два продолжение"}]]},{"kind":"p","spans":[{"t":"Абзац"}]}]`,
		"1. первый\n2) второй":                      `[{"kind":"ol","items":[[{"t":"первый"}],[{"t":"второй"}]]}]`,
		"> цитата\n> дальше":                        `[{"kind":"quote","spans":[{"t":"цитата дальше"}]}]`,
		"```\n#set page()\n**x**\n```":              `[{"kind":"pre","text":"#set page()\n**x**"}]`,
		"[ссылка](http://x) ![рис](a.png) <b>x</b>": `[{"kind":"p","spans":[{"t":"ссылка рис \u003cb\u003ex\u003c/b\u003e"}]}]`,
		`\*не курсив\*`:                             `[{"kind":"p","spans":[{"t":"*не курсив*"}]}]`,
		"":                                          `[]`,
	}
	for in, want := range cases {
		got, _ := json.Marshal(Markdown(in))
		if string(got) != want {
			t.Errorf("%q:\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestPlain(t *testing.T) {
	if got := Plain("Какой **отпуск**?\n\n- да\n- нет\n\n1. a\n2. b"); got != "Какой отпуск?\n• да\n• нет\n1. a\n2. b" {
		t.Errorf("Plain: %q", got)
	}
}
