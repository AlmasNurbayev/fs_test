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
	c.Text = requiredText(errs, "text", c.Text, maxQuestionText)
	c.Explanation = optionalText(errs, "explanation", c.Explanation, maxQuestionText)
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
	if code := checkOptions(c.Type, c.Options); code != "" {
		errs["options"] = code
	}
	if code := checkImageIDs(c.ImageIDs); code != "" {
		errs["image_ids"] = code
	}
	return errs
}

// checkOptions — 2–10 непустых вариантов, хотя бы один правильный, у одиночного выбора
// ровно один (FR-Q-4). Возвращает код ошибки или пустую строку; обрезает тексты на месте.
func checkOptions(questionType string, options []repo.Option) string {
	if len(options) < MinOptions || len(options) > MaxOptions {
		return "options_count"
	}
	errs := map[string]string{}
	correct := 0
	for i := range options {
		options[i].Text = requiredText(errs, "text", options[i].Text, maxOptionText)
		if options[i].IsCorrect {
			correct++
		}
	}
	switch {
	case errs["text"] != "":
		return "option_text"
	case correct == 0:
		return "no_correct"
	case questionType == QuestionSingle && correct > 1:
		return "single_correct"
	}
	return ""
}

// sameContent — не изменилось ли то, что у использованного вопроса менять нельзя (FR-Q-7).
// «Версия по», тема и активность сюда не входят: их менять можно.
func sameContent(a, b repo.QuestionContent) bool {
	return a.Type == b.Type && a.Text == b.Text && math.Abs(a.Weight-b.Weight) < 1e-6 &&
		samePtr(a.Difficulty, b.Difficulty) && samePtr(a.Explanation, b.Explanation) &&
		samePtr(a.SoftwareID, b.SoftwareID) && samePtr(a.VersionFromID, b.VersionFromID) &&
		slices.Equal(a.Options, b.Options) && slices.Equal(a.ImageIDs, b.ImageIDs)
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
// (question_used, FR-Q-7). target — ключ владельца темы назначения, только для переноса.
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
		}
	}
	return out
}
