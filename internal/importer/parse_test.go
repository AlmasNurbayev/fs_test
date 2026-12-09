package importer

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func codes(p *Parsed, line int) []string {
	var out []string
	for _, pr := range p.Problems {
		if pr.Row == line {
			out = append(out, pr.Column+":"+pr.Code)
		}
	}
	return out
}

func fileCode(t *testing.T, err error) string {
	t.Helper()
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("ожидалась ошибка файла, получено %v", err)
	}
	return fe.Code
}

// FR-IMP-10, разд. 5.4: порядок колонок любой, регистр и пробелы в названиях не важны,
// тип по числу правильных, версия без релиза — «3.1» = «3.1.0».
func TestParseBasics(t *testing.T) {
	data := book(t, "Вопросы", [][]any{
		{" правильные ", "ВОПРОС", "ответ 1", "Ответ  2", "Ответ 3", "Версия с", "Баллы", "Сложность", "Активен"},
		{"1", "Чем оформляется отпуск?", "Приказ", "Письмо", "", "3.1", "2,5", 2, "нет"},
		{"1;3", "Что входит в расчёт?", "Оклад", "Премия", "Надбавка", "3.1.25", "", "", ""},
	})
	p, err := parseBook(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 2 || len(p.Problems) != 0 {
		t.Fatalf("строк %d, проблемы %v", len(p.Rows), p.Problems)
	}
	a, b := p.Rows[0], p.Rows[1]
	if a.Line != 2 || a.Type != "single" || a.Weight != 2.5 || *a.Difficulty != 2 || a.Active || len(a.Options) != 2 ||
		!a.Options[0].Correct || a.Options[1].Correct || *a.VersionFrom != (Version{3, 1, 0}) {
		t.Errorf("первая строка: %+v", a)
	}
	if b.Line != 3 || b.Type != "multi" || b.Weight != 1 || b.Difficulty != nil || !b.Active || len(b.Options) != 3 ||
		!b.Options[0].Correct || b.Options[1].Correct || !b.Options[2].Correct || *b.VersionFrom != (Version{3, 1, 25}) {
		t.Errorf("вторая строка: %+v", b)
	}
}

// Разд. 5.4: числовые ячейки читаются как текст, кириллица и казахские буквы не портятся,
// пустые строки пропускаются, номера строк — по Excel.
func TestParseCellsAndLines(t *testing.T) {
	data := book(t, "Вопросы", [][]any{
		header,
		{18342, "", "", "Порт по умолчанию?", "Әдепкі порт қандай?", "один", 443, 80, 8080, "443", "80", "8080", 1, "", "", "", "", "", ""},
		{},
		{"", "", "", "Вопрос  с пробелами ", "", "", " да ", "нет", "", "", "", "", "1", "", "", "", "", "", ""},
	})
	p, err := parseBook(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 2 || p.Rows[0].Line != 2 || p.Rows[1].Line != 4 {
		t.Fatalf("строки: %+v", p.Rows)
	}
	r := p.Rows[0]
	if *r.ID != 18342 || *r.Options[0].Text != "443" || *r.Options[2].TextKK != "8080" || *r.TextKK != "Әдепкі порт қандай?" {
		t.Errorf("значения: %+v", r)
	}
	if *p.Rows[1].Text != "Вопрос  с пробелами" || *p.Rows[1].Options[0].Text != "да" {
		t.Errorf("пробелы по краям обрезаются: %+v", p.Rows[1])
	}
}

// FR-IMP-4: ошибки строки называют строку и колонку.
func TestParseRowProblems(t *testing.T) {
	cases := []struct {
		name string
		row  []any
		want []string
	}{
		{"ID не число", []any{"abc", "", "", "В", "", "", "а", "б", "", "", "", "", 1}, []string{"ID:invalid_number"}},
		{"ID с дробью", []any{"1.5", "", "", "В", "", "", "а", "б", "", "", "", "", 1}, []string{"ID:invalid_number"}},
		{"версия", []any{"", "3", "3.x", "В", "", "", "а", "б", "", "", "", "", 1}, []string{"Версия с:invalid_version", "Версия по:invalid_version"}},
		{"тип", []any{"", "", "", "В", "", "много", "а", "б", "", "", "", "", 1}, []string{"Тип:invalid_type"}},
		{"активен", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", 1, "", "", "", "", "", "возможно"}, []string{"Активен:invalid_active"}},
		{"баллы", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", 1, "много"}, []string{"Баллы:invalid_number"}},
		{"правильный вне диапазона", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", "3"}, []string{"Правильные:correct_range"}},
		{"правильный не число", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", "первый"}, []string{"Правильные:invalid_correct"}},
		{"правильный повторён", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", "1;1"}, []string{"Правильные:correct_repeat"}},
		{"нет правильных не здесь", []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", ""}, nil},
		{"пропуск варианта", []any{"", "", "", "В", "", "", "а", "", "в", "", "", "", 2}, []string{"Ответ 2:option_gap", "Правильные:correct_range"}},
	}
	for _, c := range cases {
		p, err := parseBook(t, book(t, "Вопросы", [][]any{header, c.row}))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := codes(p, 2); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, ждали %v", c.name, got, c.want)
		}
	}
}

func TestParseCorrectSeparators(t *testing.T) {
	for _, v := range []string{"1;3", "1,3", "1; 3", "1 3"} {
		p, err := parseBook(t, book(t, "Вопросы", [][]any{header, {"", "", "", "В", "", "", "а", "б", "в", "", "", "", v}}))
		if err != nil || len(p.Problems) != 0 {
			t.Fatalf("%q: %v %v", v, err, p.Problems)
		}
		if o := p.Rows[0].Options; !o[0].Correct || o[1].Correct || !o[2].Correct || p.Rows[0].Type != "multi" {
			t.Errorf("%q: %+v", v, p.Rows[0])
		}
	}
}

// Заданный тип сохраняется, чтобы сервис мог сообщить о «один» при нескольких правильных.
func TestParseExplicitType(t *testing.T) {
	p, err := parseBook(t, book(t, "Вопросы", [][]any{header, {"", "", "", "В", "", "один", "а", "б", "", "", "", "", "1;2"}}))
	if err != nil || p.Rows[0].Type != "single" || countCorrect(p.Rows[0].Options) != 2 {
		t.Fatalf("%v %+v", err, p.Rows[0])
	}
}

func TestParseRepeatedID(t *testing.T) {
	row := func(id int) []any { return []any{id, "", "", "В", "", "", "а", "б", "", "", "", "", 1} }
	p, err := parseBook(t, book(t, "Вопросы", [][]any{header, row(7), row(8), row(7)}))
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(p, 4); !slices.Equal(got, []string{"ID:id_repeat"}) || len(codes(p, 2)) != 0 {
		t.Errorf("%v", p.Problems)
	}
}

func TestParseUnknownColumnIsWarning(t *testing.T) {
	h := append(slices.Clone(header), "Ответ 11")
	p, err := parseBook(t, book(t, "Вопросы", [][]any{h, {"", "", "", "В", "", "", "а", "б", "", "", "", "", 1}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Problems) != 1 || !p.Problems[0].Warning || p.Problems[0].Code != ProblemUnknownColumn || p.Problems[0].Column != "Ответ 11" {
		t.Errorf("%v", p.Problems)
	}
	if len(p.Errors(1)) != 0 {
		t.Error("предупреждение не ошибка")
	}
}

func TestParseFileErrors(t *testing.T) {
	ok := []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", 1}
	cases := []struct {
		name, code string
		data       []byte
	}{
		{"нет колонки Правильные", CodeMissingColumn, book(t, "Вопросы", [][]any{{"Вопрос", "Ответ 1"}, {"В", "а"}})},
		{"нет колонки вопроса", CodeMissingColumn, book(t, "Вопросы", [][]any{{"Правильные", "Ответ 1"}, {"1", "а"}})},
		{"колонка дважды", CodeDuplicateCol, book(t, "Вопросы", [][]any{{"Вопрос", "вопрос", "Правильные"}, {"В", "В", "1"}})},
		{"нет строк", CodeNoRows, book(t, "Вопросы", [][]any{header})},
		{"пустой лист", CodeNoHeader, book(t, "Вопросы", nil)},
	}
	for _, c := range cases {
		if _, err := parseBook(t, c.data); fileCode(t, err) != c.code {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// Без листа «Вопросы» годится только книга из одного листа.
	if _, err := parseBook(t, book(t, "Данные", [][]any{header, ok})); err != nil {
		t.Errorf("один лист с другим именем: %v", err)
	}
	two := book(t, "Вопросы", [][]any{header, ok})
	if _, err := parseBook(t, two); err != nil {
		t.Fatal(err)
	}
}

// FR-IMP-8: не больше 5000 вопросов за раз.
func TestParseRowLimit(t *testing.T) {
	rows := [][]any{header}
	for i := 0; i <= MaxQuestions; i++ {
		rows = append(rows, []any{"", "", "", "В", "", "", "а", "б", "", "", "", "", 1})
	}
	_, err := parseBook(t, book(t, "Вопросы", rows))
	if fileCode(t, err) != CodeTooManyRows {
		t.Fatalf("%v", err)
	}
	p, err := parseBook(t, book(t, "Вопросы", rows[:MaxQuestions+1]))
	if err != nil || len(p.Rows) != MaxQuestions {
		t.Fatalf("ровно %d вопросов допустимо: %v", MaxQuestions, err)
	}
}

func TestParseNotSpreadsheet(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("текст"), []byte(strings.Repeat("PK", 100))} {
		if _, err := Open(data); fileCode(t, err) != CodeNotSpreadsheet {
			t.Errorf("%q: %v", data, err)
		}
	}
}
