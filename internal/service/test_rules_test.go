package service

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

func validTest() repo.TestFields {
	name := " Расчёт отпускных "
	return repo.TestFields{
		Name: &name, LangRU: true, PassMode: "percent", PassScore: 70, MaxAttempts: 1, ResultVisibility: "summary",
	}
}

// FR-T-1, FR-T-16, решение 83: название на любом из языков, хотя бы один язык прохождения.
func TestNormalizeTest(t *testing.T) {
	f := validTest()
	if errs := normalizeTest(&f); len(errs) != 0 || *f.Name != "Расчёт отпускных" {
		t.Fatalf("верный: %v %q", errs, *f.Name)
	}
	kk, blank, short, long := "Демалыс", "  ", 30, maxTimeLimitSec+1
	f = validTest()
	f.Name, f.NameKK = &blank, &kk
	if errs := normalizeTest(&f); len(errs) != 0 || f.Name != nil {
		t.Fatalf("только казахское название: %v", errs)
	}
	for _, c := range []struct {
		change func(*repo.TestFields)
		want   map[string]string
	}{
		{func(f *repo.TestFields) { f.Name = nil }, map[string]string{"name": "name_any_language"}},
		{func(f *repo.TestFields) { f.LangRU = false }, map[string]string{"lang_ru": "language_required"}},
		{func(f *repo.TestFields) { f.TimeLimitSec = &short }, map[string]string{"time_limit_sec": "invalid"}},
		{func(f *repo.TestFields) { f.TimeLimitSec = &long }, map[string]string{"time_limit_sec": "invalid"}},
		{func(f *repo.TestFields) { f.PassScore = 101 }, map[string]string{"pass_score": "invalid"}},
		{func(f *repo.TestFields) { f.PassMode, f.PassScore = "points", 101 }, map[string]string{}},
		{func(f *repo.TestFields) { f.PassScore = -1 }, map[string]string{"pass_score": "invalid"}},
		{func(f *repo.TestFields) { f.PassMode = "x" }, map[string]string{"pass_mode": "invalid"}},
		{func(f *repo.TestFields) { f.MaxAttempts = 0 }, map[string]string{"max_attempts": "invalid"}},
		{func(f *repo.TestFields) { f.ResultVisibility = "" }, map[string]string{"result_visibility": "invalid"}},
	} {
		f := validTest()
		c.change(&f)
		if got := normalizeTest(&f); !maps.Equal(got, c.want) {
			t.Errorf("получили %v, ждали %v", got, c.want)
		}
	}
}

func TestCheckRuleShape(t *testing.T) {
	rule := func(topic int64, n int) repo.TestRule { return repo.TestRule{TopicID: topic, QuestionCount: n} }
	for _, c := range []struct {
		rules []repo.TestRule
		min   int
		want  map[string]string
	}{
		{nil, 1, map[string]string{"rules": "required"}},
		{[]repo.TestRule{rule(1, 5), rule(2, 5)}, 1, map[string]string{}},
		{[]repo.TestRule{rule(1, 5), rule(1, 5)}, 1, map[string]string{"rules.1.topic_id": "duplicate"}},
		{[]repo.TestRule{rule(0, 0)}, 1, map[string]string{"rules.0.topic_id": "required", "rules.0.question_count": "invalid"}},
		{[]repo.TestRule{rule(1, 0)}, 0, map[string]string{}},
		{[]repo.TestRule{rule(1, maxRuleQuestions+1)}, 0, map[string]string{"rules.0.question_count": "invalid"}},
		{make([]repo.TestRule, maxTestRules+1), 0, map[string]string{"rules": "too_long"}},
	} {
		if got := checkRuleShape(c.rules, c.min); !maps.Equal(got, c.want) {
			t.Errorf("получили %v, ждали %v", got, c.want)
		}
	}
}

// FR-T-4, FR-T-5, решение 84: правило по теме и по её подтеме делят вопросы.
func TestShortages(t *testing.T) {
	// Темы: 1 → 2 → 3 и отдельная 4.
	rules := []repo.TestRule{
		{TopicID: 1, IncludeSubtopics: true, QuestionCount: 10},
		{TopicID: 2, IncludeSubtopics: true, QuestionCount: 5},
		{TopicID: 3, QuestionCount: 2},
		{TopicID: 4, QuestionCount: 3},
	}
	paths := [][]int64{{1}, {1, 2}, {1, 2, 3}, {4}}
	needed := neededByRule(rules, paths)
	if !slices.Equal(needed, []int{17, 7, 2, 3}) {
		t.Fatalf("нужно: %v", needed)
	}
	// Без подтем правило по теме 1 с подтемами ничего не делит.
	rules[0].IncludeSubtopics = false
	if got := neededByRule(rules, paths); got[0] != 10 {
		t.Fatalf("без подтем: %v", got)
	}
	rules[0].IncludeSubtopics = true

	pool := repo.Pool{Rules: []repo.PoolCounts{{RU: 16, KK: 17}, {RU: 7, KK: 7}, {RU: 2, KK: 1}, {RU: 3}}}
	got := shortages(repo.TestFields{LangRU: true, LangKK: true}, rules, needed, pool)
	want := []Shortage{
		{Rule: 0, TopicID: 1, Lang: "ru", Needed: 17, Available: 16},
		{Rule: 2, TopicID: 3, Lang: "kk", Needed: 2, Available: 1},
		{Rule: 3, TopicID: 4, Lang: "kk", Needed: 3, Available: 0},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("нехватка: %+v", got)
	}
	// Неотмеченный язык не проверяется.
	if got := shortages(repo.TestFields{LangRU: true}, rules, needed, pool); len(got) != 1 {
		t.Fatalf("только русский: %+v", got)
	}
}

func TestCopyName(t *testing.T) {
	if copyName(nil, " (копия)") != nil {
		t.Fatal("пустое название должно остаться пустым")
	}
	short := "Кадры"
	if got := *copyName(&short, " (копия)"); got != "Кадры (копия)" {
		t.Fatalf("получили %q", got)
	}
	long := strings.Repeat("я", maxTestName)
	got := []rune(*copyName(&long, " (копия)"))
	if len(got) != maxTestName || !strings.HasSuffix(string(got), " (копия)") {
		t.Fatalf("длина %d", len(got))
	}
}

// FR-T-9: без числа выдаётся весь набор; пустой набор, повторы и лишнее число — ошибки.
func TestCheckList(t *testing.T) {
	two, three := 2, 3
	if got, errs := checkList([]int64{1, 2, 3}, nil); *got != 3 || len(errs) != 0 {
		t.Fatalf("по умолчанию все: %d %v", *got, errs)
	}
	if got, errs := checkList([]int64{1, 2, 3}, &two); *got != 2 || len(errs) != 0 {
		t.Fatalf("часть набора: %d %v", *got, errs)
	}
	for name, c := range map[string]struct {
		ids   []int64
		count *int
		field string
	}{
		"пусто":          {nil, nil, "question_ids"},
		"повтор":         {[]int64{1, 1}, nil, "question_ids"},
		"больше набора":  {[]int64{1, 2}, &three, "list_count"},
		"слишком длинно": {make([]int64, maxListQuestions+1), nil, "question_ids"},
	} {
		if _, errs := checkList(c.ids, c.count); errs[c.field] == "" {
			t.Errorf("%s: %v", name, errs)
		}
	}
}

func TestListShortages(t *testing.T) {
	text, off := "в", "inactive"
	list := []repo.ListQuestion{
		{ID: 1, Text: &text, TextKK: &text},
		{ID: 2, Text: &text},
		{ID: 3, Text: &text, TextKK: &text, Problem: &off},
	}
	if got := listCounts(list, nil); got != (repo.PoolCounts{RU: 2, KK: 1}) {
		t.Fatalf("подсчёт: %+v", got)
	}
	if got := listCounts(list, []int64{1}); got != (repo.PoolCounts{RU: 1, KK: 0}) {
		t.Fatalf("без вопроса 1: %+v", got)
	}
	two := 2
	got := listShortages(repo.TestFields{LangRU: true, LangKK: true, ListCount: &two}, listCounts(list, nil))
	if !slices.Equal(got, []Shortage{{Rule: -1, Lang: "kk", Needed: 2, Available: 1}}) {
		t.Fatalf("нехватка: %+v", got)
	}
}
