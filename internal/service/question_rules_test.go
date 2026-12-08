package service

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

func validContent() repo.QuestionContent {
	return repo.QuestionContent{
		Type: QuestionSingle, Text: new("Вопрос"), Weight: 1,
		Options: []repo.Option{{Text: new("Да"), IsCorrect: true}, {Text: new("Нет")}},
	}
}

// Проверки вопроса (FR-Q-2…4).
func TestNormalizeQuestion(t *testing.T) {
	opts := func(correct ...bool) []repo.Option {
		var o []repo.Option
		for _, c := range correct {
			o = append(o, repo.Option{Text: new("Вариант"), IsCorrect: c})
		}
		return o
	}
	for _, c := range []struct {
		name   string
		change func(*repo.QuestionContent)
		field  string
		code   string
	}{
		{"верный", func(*repo.QuestionContent) {}, "", ""},
		{"пустой текст", func(q *repo.QuestionContent) { q.Text = new("  ") }, "text", "language_text"},
		{"длинный текст", func(q *repo.QuestionContent) { q.Text = new(strings.Repeat("я", 4001)) }, "text", "too_long"},
		{"неизвестный тип", func(q *repo.QuestionContent) { q.Type = "x" }, "type", "invalid"},
		{"один вариант", func(q *repo.QuestionContent) { q.Options = opts(true) }, "options", "options_count"},
		{"11 вариантов", func(q *repo.QuestionContent) {
			q.Options = opts(true, false, false, false, false, false, false, false, false, false, false)
		}, "options", "options_count"},
		{"пустой вариант", func(q *repo.QuestionContent) { q.Options[1].Text = new(" ") }, "options", "options_ru"},
		{"нет правильного", func(q *repo.QuestionContent) { q.Options = opts(false, false) }, "options", "no_correct"},
		{"два правильных у одиночного", func(q *repo.QuestionContent) { q.Options = opts(true, true) }, "options", "single_correct"},
		{"два правильных у множественного", func(q *repo.QuestionContent) { q.Type, q.Options = QuestionMulti, opts(true, true) }, "", ""},
		{"нулевой вес", func(q *repo.QuestionContent) { q.Weight = 0 }, "weight", "invalid"},
		{"вес мельче сотых", func(q *repo.QuestionContent) { q.Weight = 1.005 }, "weight", "invalid"},
		{"вес с сотыми", func(q *repo.QuestionContent) { q.Weight = 0.29 }, "", ""},
		{"сложность 4", func(q *repo.QuestionContent) { q.Difficulty = new(4) }, "difficulty", "invalid"},
	} {
		q := validContent()
		c.change(&q)
		errs := normalizeQuestion(&q)
		if c.field == "" {
			if len(errs) != 0 {
				t.Errorf("%s: ошибки %v", c.name, errs)
			}
		} else if errs[c.field] != c.code {
			t.Errorf("%s: %v, ждали %s=%s", c.name, errs, c.field, c.code)
		}
	}
}

// Пробелы обрезаются, исходный список вариантов не меняется.
func TestNormalizeQuestionTrims(t *testing.T) {
	src := []repo.Option{{Text: new(" Да "), IsCorrect: true}, {Text: new("Нет")}}
	q := repo.QuestionContent{Type: QuestionSingle, Text: new(" Вопрос "), Weight: 1, Explanation: new("  "), Options: src}
	if errs := normalizeQuestion(&q); len(errs) != 0 {
		t.Fatal(errs)
	}
	if *q.Text != "Вопрос" || *q.Options[0].Text != "Да" || q.Explanation != nil || *src[0].Text != " Да " {
		t.Fatalf("%+v, исходные: %+v", q, src)
	}
}

// Что запрещено менять у использованного вопроса (FR-Q-7).
func TestKeepsContent(t *testing.T) {
	a := validContent()
	b := validContent()
	b.VersionToID = new(int64(5)) // закрыть диапазон можно
	if !keepsContent(a, b) {
		t.Fatal("версия по не должна считаться изменением содержимого")
	}
	b = validContent()
	b.Options[0], b.Options[1] = b.Options[1], b.Options[0]
	if keepsContent(a, b) {
		t.Fatal("перестановка вариантов — изменение")
	}
	b = validContent()
	b.Explanation = new("п")
	if keepsContent(a, b) {
		t.Fatal("пояснение — изменение")
	}
	b = validContent()
	b.ImageIDs = []int64{1}
	if keepsContent(a, b) {
		t.Fatal("картинки — изменение (FR-Q-7)")
	}
	b.ImageIDs = []int64{}
	if !keepsContent(a, b) {
		t.Fatal("пустой список картинок — не изменение")
	}
}

func TestBulkProblems(t *testing.T) {
	client := int64(5)
	found := []repo.QuestionState{{ID: 1, InTest: true}, {ID: 2, OwnerClientID: &client}, {ID: 3, Used: true, InTest: true}}
	library := ownerKey(nil)
	for name, c := range map[string]struct {
		action string
		target *int64
		want   []BulkProblem
	}{
		"перенос в библиотеку": {BulkMove, &library, []BulkProblem{{2, "foreign_owner"}, {4, "not_found"}}},
		"отключение":           {BulkDeactivate, nil, []BulkProblem{{4, "not_found"}}},
		"удаление":             {BulkDelete, nil, []BulkProblem{{1, "question_in_test"}, {3, "question_used"}, {4, "not_found"}}},
	} {
		got := bulkProblems(c.action, []int64{1, 2, 3, 4}, found, c.target)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, ждали %v", name, got, c.want)
		}
	}
}

// FR-LANG-2: на каждом языке — вопрос и все варианты или ничего, нужен хотя бы один язык;
// пояснения независимы.
func TestLanguages(t *testing.T) {
	str := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	// пустая строка — поле не заполнено
	content := func(ru, kk string, options ...[2]string) repo.QuestionContent {
		c := repo.QuestionContent{Type: QuestionSingle, Weight: 1, Text: str(ru), TextKK: str(kk)}
		for i, o := range options {
			c.Options = append(c.Options, repo.Option{Text: str(o[0]), TextKK: str(o[1]), IsCorrect: i == 0})
		}
		return c
	}
	explained := func(c repo.QuestionContent, ru, kk string) repo.QuestionContent {
		c.Explanation, c.ExplanationKK = str(ru), str(kk)
		return c
	}
	russian := content("Вопрос", "", [2]string{"Да", ""}, [2]string{"Нет", ""})
	kazakh := content("", "Сұрақ", [2]string{"", "Иә"}, [2]string{"", "Жоқ"})
	both := content("Вопрос", "Сұрақ", [2]string{"Да", "Иә"}, [2]string{"Нет", "Жоқ"})
	for _, c := range []struct {
		name string
		in   repo.QuestionContent
		want map[string]string
	}{
		{"только русский", russian, map[string]string{}},
		{"только казахский", kazakh, map[string]string{}},
		{"оба", both, map[string]string{}},
		{"пустые строки — не язык", content("Вопрос", " ", [2]string{"Да", " "}, [2]string{"Нет", ""}), map[string]string{}},
		{"казахское пояснение у русского вопроса", explained(russian, "", "Түсіндірме"), map[string]string{}},
		{"русское пояснение у казахского вопроса", explained(kazakh, "Пояснение", ""), map[string]string{}},
		{"ни одного языка", content("", "", [2]string{"", ""}, [2]string{"", ""}),
			map[string]string{"text": "any_language", "options": "option_text"}},
		{"только пояснение", explained(content("", "", [2]string{"", ""}, [2]string{"", ""}), "Пояснение", "Түсіндірме"),
			map[string]string{"text": "any_language", "options": "option_text"}},
		{"не все русские варианты", content("Вопрос", "", [2]string{"Да", ""}, [2]string{"", ""}), map[string]string{"options": "options_ru"}},
		{"не все казахские варианты", content("Вопрос", "Сұрақ", [2]string{"Да", "Иә"}, [2]string{"Нет", ""}),
			map[string]string{"options": "options_kk"}},
		{"казахский текст без вариантов", content("Вопрос", "Сұрақ", [2]string{"Да", ""}, [2]string{"Нет", ""}),
			map[string]string{"options": "options_kk"}},
		{"казахские варианты без текста", content("", "", [2]string{"", "Иә"}, [2]string{"", "Жоқ"}),
			map[string]string{"text_kk": "language_text"}},
		{"вопрос и варианты на разных языках", content("", "Сұрақ", [2]string{"Да", ""}, [2]string{"Нет", ""}),
			map[string]string{"text": "language_text", "options": "options_kk"}},
		{"длинный вариант", content("", "Сұрақ", [2]string{"", strings.Repeat("ә", maxOptionText+1)}, [2]string{"", "Жоқ"}),
			map[string]string{"options": "too_long"}},
	} {
		if got := normalizeQuestion(&c.in); !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, ожидалось %v", c.name, got, c.want)
		}
	}
}

// FR-LANG-4: у использованного вопроса язык добавляется, но не меняется и не убирается;
// пояснение добавляется только как перевод имеющегося.
func TestKeepsContentLanguages(t *testing.T) {
	russian := validContent()
	both := validContent()
	both.TextKK = new("Сұрақ")
	both.Options = []repo.Option{
		{Text: new("Да"), TextKK: new("Иә"), IsCorrect: true},
		{Text: new("Нет"), TextKK: new("Жоқ")},
	}
	kazakh := both
	kazakh.Text = nil
	kazakh.Options = []repo.Option{{TextKK: new("Иә"), IsCorrect: true}, {TextKK: new("Жоқ")}}
	explained := func(c repo.QuestionContent, ru, kk *string) repo.QuestionContent {
		c.Explanation, c.ExplanationKK = ru, kk
		return c
	}
	ru, kk := new("Пояснение"), new("Түсіндірме")
	retitled := both
	retitled.TextKK = new("Басқа сұрақ")
	reworded := both
	reworded.Options = []repo.Option{{Text: new("Да"), TextKK: new("Басқа"), IsCorrect: true}, both.Options[1]}
	for _, c := range []struct {
		name      string
		cur, next repo.QuestionContent
		want      bool
	}{
		{"добавить казахский", russian, both, true},
		{"добавить русский", kazakh, both, true},
		{"то же самое", both, both, true},
		{"перевести пояснение на казахский", explained(russian, ru, nil), explained(both, ru, kk), true},
		{"перевести пояснение на русский", explained(kazakh, nil, kk), explained(kazakh, ru, kk), true},
		{"новое пояснение там, где его не было", russian, explained(russian, ru, nil), false},
		{"новое пояснение сразу на двух языках", russian, explained(both, ru, kk), false},
		{"изменить пояснение", explained(russian, ru, nil), explained(russian, new("Другое"), nil), false},
		{"убрать пояснение", explained(both, ru, kk), explained(both, ru, nil), false},
		{"изменить текст", both, retitled, false},
		{"изменить вариант", both, reworded, false},
		{"убрать казахский", both, russian, false},
		{"убрать русский", both, kazakh, false},
		{"заменить русский казахским", russian, kazakh, false},
	} {
		if got := keepsContent(c.cur, c.next); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
