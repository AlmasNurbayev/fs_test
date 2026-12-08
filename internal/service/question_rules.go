package service

import (
	"math"
	"slices"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Правила содержимого вопроса (FR-Q-1…4): без HTTP и базы, покрыты unit-тестами.

const (
	QuestionSingle = "single" // одиночный выбор (FR-Q-2)
	QuestionMulti  = "multi"  // множественный выбор (FR-Q-3)

	MinOptions = 2
	MaxOptions = 10
	maxImages  = 10 // картинок у вопроса (FR-IMG-1)

	maxQuestionText = 4000
	maxOptionText   = 1000
	maxWeight       = 9999.99 // numeric(6,2)
)

// normalizeQuestion обрезает пробелы и проверяет содержимое вопроса. Ключи ошибок — поля
// запроса; для вариантов одна ошибка на весь список.
func normalizeQuestion(c *repo.QuestionContent) map[string]string {
	errs := map[string]string{}
	c.Text = optionalText(errs, "text", c.Text, maxQuestionText)
	c.Explanation = optionalText(errs, "explanation", c.Explanation, maxQuestionText)
	c.TextKK = optionalText(errs, "text_kk", c.TextKK, maxQuestionText)
	c.ExplanationKK = optionalText(errs, "explanation_kk", c.ExplanationKK, maxQuestionText)
	if c.Type != QuestionSingle && c.Type != QuestionMulti {
		errs["type"] = "invalid"
	}
	// Вес — больше нуля, не мельче сотых.
	cents := c.Weight * 100
	if c.Weight <= 0 || c.Weight > maxWeight || math.Abs(cents-math.Round(cents)) > 1e-6 {
		errs["weight"] = "invalid"
	}
	if c.Difficulty != nil && (*c.Difficulty < 1 || *c.Difficulty > 3) {
		errs["difficulty"] = "invalid"
	}
	c.Options = slices.Clone(c.Options)
	optionsCode := checkOptions(c.Type, c.Options)
	if optionsCode == "options_count" {
		errs["options"] = optionsCode
	}
	checkLanguages(*c, errs)
	// Незаполненные тексты вариантов важнее отметок правильных ответов.
	if errs["options"] == "" && optionsCode != "" {
		errs["options"] = optionsCode
	}
	if code := checkImageIDs(c.ImageIDs); code != "" {
		errs["image_ids"] = code
	}
	return errs
}

// checkLanguages — каждый язык заполнен целиком (текст вопроса и всех вариантов) или не
// заполнен вовсе, и хотя бы один заполнен (FR-LANG-2). Пояснения на это не влияют. Не затирает
// уже найденные ошибки тех же полей.
func checkLanguages(c repo.QuestionContent, errs map[string]string) {
	fail := func(field, code string) {
		if errs[field] == "" {
			errs[field] = code
		}
	}
	started := false
	for _, lang := range []struct {
		field, optionsCode string
		text               *string
		option             func(repo.Option) *string
	}{
		{"text", "options_ru", c.Text, func(o repo.Option) *string { return o.Text }},
		{"text_kk", "options_kk", c.TextKK, func(o repo.Option) *string { return o.TextKK }},
	} {
		filled := 0
		for _, o := range c.Options {
			if lang.option(o) != nil {
				filled++
			}
		}
		if lang.text == nil && filled == 0 {
			continue
		}
		started = true
		if lang.text == nil {
			fail(lang.field, "language_text")
		}
		if filled < len(c.Options) {
			fail("options", lang.optionsCode)
		}
	}
	if !started {
		fail("text", "any_language")
		fail("options", "option_text")
	}
}

// checkOptions — 2–10 вариантов, хотя бы один правильный, у одиночного выбора ровно один
// (FR-Q-4). Возвращает код ошибки или пустую строку; обрезает тексты на месте, пустые — nil.
// Заполненность по языкам проверяет checkLanguages.
func checkOptions(questionType string, options []repo.Option) string {
	errs := map[string]string{}
	correct := 0
	for i := range options {
		options[i].Text = optionalText(errs, "text", options[i].Text, maxOptionText)
		options[i].TextKK = optionalText(errs, "text_kk", options[i].TextKK, maxOptionText)
		if options[i].IsCorrect {
			correct++
		}
	}
	switch {
	case len(options) < MinOptions || len(options) > MaxOptions:
		return "options_count"
	case len(errs) > 0:
		return "too_long"
	case correct == 0:
		return "no_correct"
	case questionType == QuestionSingle && correct > 1:
		return "single_correct"
	}
	return ""
}

// keepsContent — не меняет ли next то, что у использованного вопроса cur менять нельзя
// (FR-Q-7). «Версия по», тема и активность сюда не входят: их менять можно. Отсутствовавший
// язык можно добавить, заполненные тексты не меняются (FR-LANG-4).
func keepsContent(cur, next repo.QuestionContent) bool {
	return cur.Type == next.Type && math.Abs(cur.Weight-next.Weight) < 1e-6 &&
		samePtr(cur.Difficulty, next.Difficulty) &&
		samePtr(cur.SoftwareID, next.SoftwareID) && samePtr(cur.VersionFromID, next.VersionFromID) &&
		slices.Equal(cur.ImageIDs, next.ImageIDs) &&
		keepsText(cur.Text, next.Text) && keepsText(cur.TextKK, next.TextKK) &&
		keepsExplanation(cur.Explanation, next.Explanation, cur.ExplanationKK) &&
		keepsExplanation(cur.ExplanationKK, next.ExplanationKK, cur.Explanation) &&
		slices.EqualFunc(cur.Options, next.Options, func(a, b repo.Option) bool {
			return a.IsCorrect == b.IsCorrect && keepsText(a.Text, b.Text) && keepsText(a.TextKK, b.TextKK)
		})
}

// keepsText — текст не тронут: его не было или он остался тем же.
func keepsText(was, now *string) bool { return was == nil || samePtr(was, now) }

// keepsExplanation — пояснение не тронуто. Отсутствовавшее добавляется только как перевод:
// когда пояснение уже есть на другом языке (other).
func keepsExplanation(was, now, other *string) bool {
	if was == nil {
		return now == nil || other != nil
	}
	return samePtr(was, now)
}

// checkImageIDs — не больше maxImages картинок и без повторов (FR-IMG-1).
func checkImageIDs(ids []int64) string {
	if len(ids) > maxImages {
		return "too_many_images"
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id < 1 || seen[id] {
			return "invalid"
		}
		seen[id] = true
	}
	return ""
}

func samePtr[T comparable](a, b *T) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// versionNumber — номер версии для сравнения «по не раньше с» (как sort_key в базе).
func versionNumber(v repo.SoftwareVersion) int64 {
	return int64(v.Major)*100_000_000 + int64(v.Minor)*10_000 + int64(v.Release)
}

// BulkProblem — почему вопрос не подходит для массового действия.
type BulkProblem struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

// bulkProblems — вопросы, из-за которых действие отклоняется целиком: нет такого (not_found),
// другой владелец при переносе (foreign_owner, FR-OWN-3), использованный при удалении
// (question_used, FR-Q-7), из набора тестирования (question_in_test, FR-T-9). target — ключ владельца темы назначения, только для переноса.
func bulkProblems(action string, ids []int64, found []repo.QuestionState, target *int64) []BulkProblem {
	byID := make(map[int64]repo.QuestionState, len(found))
	for _, q := range found {
		byID[q.ID] = q
	}
	var out []BulkProblem
	for _, id := range ids {
		q, ok := byID[id]
		switch {
		case !ok:
			out = append(out, BulkProblem{id, "not_found"})
		case action == BulkMove && ownerKey(q.OwnerClientID) != *target:
			out = append(out, BulkProblem{id, "foreign_owner"})
		case action == BulkDelete && q.Used:
			out = append(out, BulkProblem{id, "question_used"})
		case action == BulkDelete && q.InTest:
			out = append(out, BulkProblem{id, "question_in_test"})
		}
	}
	return out
}
