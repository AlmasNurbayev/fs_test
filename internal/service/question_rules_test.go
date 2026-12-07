package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

func validContent() repo.QuestionContent {
	return repo.QuestionContent{
		Type: QuestionSingle, Text: "Вопрос", Weight: 1,
		Options: []repo.Option{{Text: "Да", IsCorrect: true}, {Text: "Нет"}},
	}
}

// Проверки вопроса (FR-Q-2…4).
func TestNormalizeQuestion(t *testing.T) {
	opts := func(correct ...bool) []repo.Option {
		var o []repo.Option
		for _, c := range correct {
			o = append(o, repo.Option{Text: "Вариант", IsCorrect: c})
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
		{"пустой текст", func(q *repo.QuestionContent) { q.Text = "  " }, "text", "required"},
		{"длинный текст", func(q *repo.QuestionContent) { q.Text = strings.Repeat("я", 4001) }, "text", "too_long"},
		{"неизвестный тип", func(q *repo.QuestionContent) { q.Type = "x" }, "type", "invalid"},
		{"один вариант", func(q *repo.QuestionContent) { q.Options = opts(true) }, "options", "options_count"},
		{"11 вариантов", func(q *repo.QuestionContent) {
			q.Options = opts(true, false, false, false, false, false, false, false, false, false, false)
		}, "options", "options_count"},
		{"пустой вариант", func(q *repo.QuestionContent) { q.Options[1].Text = " " }, "options", "option_text"},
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
	src := []repo.Option{{Text: " Да ", IsCorrect: true}, {Text: "Нет"}}
	q := repo.QuestionContent{Type: QuestionSingle, Text: " Вопрос ", Weight: 1, Explanation: new("  "), Options: src}
	if errs := normalizeQuestion(&q); len(errs) != 0 {
		t.Fatal(errs)
	}
	if q.Text != "Вопрос" || q.Options[0].Text != "Да" || q.Explanation != nil || src[0].Text != " Да " {
		t.Fatalf("%+v, исходные: %+v", q, src)
	}
}

// Что запрещено менять у использованного вопроса (FR-Q-7).
func TestSameContent(t *testing.T) {
	a := validContent()
	b := validContent()
	b.VersionToID = new(int64(5)) // закрыть диапазон можно
	if !sameContent(a, b) {
		t.Fatal("версия по не должна считаться изменением содержимого")
	}
	b = validContent()
	b.Options[0], b.Options[1] = b.Options[1], b.Options[0]
	if sameContent(a, b) {
		t.Fatal("перестановка вариантов — изменение")
	}
	b = validContent()
	b.Explanation = new("п")
	if sameContent(a, b) {
		t.Fatal("пояснение — изменение")
	}
	b = validContent()
	b.ImageIDs = []int64{1}
	if sameContent(a, b) {
		t.Fatal("картинки — изменение (FR-Q-7)")
	}
	b.ImageIDs = []int64{}
	if !sameContent(a, b) {
		t.Fatal("пустой список картинок — не изменение")
	}
}

func TestBulkProblems(t *testing.T) {
	client := int64(5)
	found := []repo.QuestionState{{ID: 1}, {ID: 2, OwnerClientID: &client}, {ID: 3, Used: true}}
	library := ownerKey(nil)
	for name, c := range map[string]struct {
		action string
		target *int64
		want   []BulkProblem
	}{
		"перенос в библиотеку": {BulkMove, &library, []BulkProblem{{2, "foreign_owner"}, {4, "not_found"}}},
		"отключение":           {BulkDeactivate, nil, []BulkProblem{{4, "not_found"}}},
		"удаление":             {BulkDelete, nil, []BulkProblem{{3, "question_used"}, {4, "not_found"}}},
	} {
		got := bulkProblems(c.action, []int64{1, 2, 3, 4}, found, c.target)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, ждали %v", name, got, c.want)
		}
	}
}
