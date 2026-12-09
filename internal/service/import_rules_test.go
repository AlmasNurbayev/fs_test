package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/importer"
)

func ptr(s string) *string { return &s }

func importRow(change func(*importer.Row)) importer.Row {
	r := importer.Row{
		Line: 5, Text: ptr("Вопрос"), Type: "single", Weight: 1, Active: true,
		Options: []importer.Option{{Text: ptr("а"), Correct: true}, {Text: ptr("б")}},
	}
	if change != nil {
		change(&r)
	}
	return r
}

func columnsOf(p []importer.Problem) []string {
	var out []string
	for _, x := range p {
		out = append(out, x.Column+":"+x.Code)
	}
	return out
}

// FR-IMP-4: ошибки содержимого называют колонку файла.
func TestCheckImportRow(t *testing.T) {
	long := strings.Repeat("я", maxQuestionText+1)
	cases := []struct {
		name   string
		change func(*importer.Row)
		want   []string
	}{
		{"верная строка", nil, nil},
		{"казахский целиком", func(r *importer.Row) {
			r.TextKK = ptr("Сұрақ")
			r.Options[0].TextKK, r.Options[1].TextKK = ptr("а"), ptr("б")
		}, nil},
		{"текст вопроса пуст при заполненных вариантах", func(r *importer.Row) {
			r.Text = nil
		}, []string{"Вопрос:language_text"}},
		{"ничего не заполнено", func(r *importer.Row) {
			r.Text, r.Options = nil, []importer.Option{{}, {}}
		}, []string{"Ответ 1:option_text", "Вопрос:any_language"}},
		{"один вариант", func(r *importer.Row) { r.Options = r.Options[:1] }, []string{"Ответ 1:options_count"}},
		{"нет правильного", func(r *importer.Row) { r.Options[0].Correct = false }, []string{"Правильные:no_correct"}},
		{"один при двух правильных", func(r *importer.Row) { r.Options[1].Correct = true }, []string{"Правильные:single_correct"}},
		{"казахский не целиком", func(r *importer.Row) {
			r.TextKK = ptr("Сұрақ")
			r.Options[0].TextKK = ptr("а")
		}, []string{"Ответ 2 (каз):options_kk"}},
		{"русский не целиком", func(r *importer.Row) { r.Options[1].Text = nil; r.Options[1].TextKK = ptr("б") },
			[]string{"Ответ 2:options_ru", "Вопрос (каз):language_text"}},
		{"казахский вариант без вопроса", func(r *importer.Row) {
			r.Options[0].TextKK, r.Options[1].TextKK = ptr("а"), ptr("б")
		}, []string{"Вопрос (каз):language_text"}},
		{"слишком длинный вопрос", func(r *importer.Row) { r.Text = &long }, []string{"Вопрос:too_long"}},
		{"слишком длинный вариант", func(r *importer.Row) { r.Options[1].Text = ptr(strings.Repeat("я", maxOptionText+1)) }, []string{"Ответ 2:too_long"}},
		{"вес", func(r *importer.Row) { r.Weight = 0 }, []string{"Баллы:invalid"}},
		{"сложность", func(r *importer.Row) { d := 4; r.Difficulty = &d }, []string{"Сложность:invalid"}},
	}
	for _, c := range cases {
		got := columnsOf(CheckImportRow(importRow(c.change), nil))
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, ждали %v", c.name, got, c.want)
		}
	}
}

// Проблема разбора (пропуск варианта) не дублируется ошибкой вариантов.
func TestCheckImportRowSkipsReportedOptions(t *testing.T) {
	r := importRow(func(r *importer.Row) { r.Options = append(r.Options, importer.Option{}) })
	reported := []importer.Problem{{Row: 5, Column: "Ответ 3", Code: importer.ProblemOptionGap}}
	if got := CheckImportRow(r, reported); len(got) != 0 {
		t.Errorf("повтор: %v", got)
	}
	if got := CheckImportRow(r, nil); len(got) == 0 {
		t.Error("без сообщения разбора ошибка вариантов нужна")
	}
}

// Примеры шаблона (FR-IMP-2) проходят и проверки содержимого: файл из шаблона, не тронутый
// пользователем, не даёт ошибок.
func TestTemplateExamplesAreValid(t *testing.T) {
	data, err := importer.Template()
	if err != nil {
		t.Fatal(err)
	}
	src, err := importer.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := importer.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rows {
		if got := CheckImportRow(r, p.Problems); len(got) != 0 {
			t.Errorf("строка %d: %v", r.Line, got)
		}
	}
}
