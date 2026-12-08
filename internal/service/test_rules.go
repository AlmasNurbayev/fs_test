package service

import (
	"slices"
	"strconv"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Правила тестирования (FR-T-1, FR-T-2, FR-T-4, FR-T-16): без HTTP и базы, покрыты unit-тестами.

const (
	maxTestRules     = 100
	maxRuleQuestions = 1000
	maxTimeLimitSec  = 24 * 60 * 60
	maxPassPoints    = 999_999.99 // numeric(8,2)
	maxTestAttempts  = 100
	maxListQuestions = 500 // в наборе конкретных вопросов (FR-T-9)
)

// Откуда берутся вопросы тестирования.
const (
	SourceRules = "rules" // правила «тема → N вопросов» (FR-T-2)
	SourceList  = "list"  // набор конкретных вопросов (FR-T-9)
)

var (
	passModes          = []string{"percent", "points"}
	resultVisibilities = []string{"none", "summary", "review", "review_with_answers"}
)

// maxTestName — длина названия тестирования в символах.
const maxTestName = 200

// normalizeTest обрезает строки и проверяет поля; ошибки — по именам полей запроса.
func normalizeTest(f *repo.TestFields) map[string]string {
	errs := map[string]string{}
	f.Name = optionalText(errs, "name", f.Name, maxTestName)
	f.NameKK = optionalText(errs, "name_kk", f.NameKK, maxTestName)
	if f.Name == nil && f.NameKK == nil {
		errs["name"] = "name_any_language"
	}
	f.Description = optionalText(errs, "description", f.Description, 4000)
	f.DescriptionKK = optionalText(errs, "description_kk", f.DescriptionKK, 4000)
	if !f.LangRU && !f.LangKK {
		errs["lang_ru"] = "language_required"
	}
	if f.TimeLimitSec != nil && (*f.TimeLimitSec < 60 || *f.TimeLimitSec > maxTimeLimitSec) {
		errs["time_limit_sec"] = "invalid"
	}
	if !slices.Contains(passModes, f.PassMode) {
		errs["pass_mode"] = "invalid"
	}
	if f.PassScore < 0 || f.PassScore > maxPassPoints || (f.PassMode == "percent" && f.PassScore > 100) {
		errs["pass_score"] = "invalid"
	}
	if f.MaxAttempts < 1 || f.MaxAttempts > maxTestAttempts {
		errs["max_attempts"] = "invalid"
	}
	if !slices.Contains(resultVisibilities, f.ResultVisibility) {
		errs["result_visibility"] = "invalid"
	}
	return errs
}

// ruleField — имя поля правила в ошибке: rules.0.topic_id.
func ruleField(i int, name string) string { return "rules." + strconv.Itoa(i) + "." + name }

// checkRuleShape проверяет список правил без обращения к базе. minCount — наименьшее число
// вопросов: при предварительном подсчёте автор его мог ещё не ввести.
func checkRuleShape(rules []repo.TestRule, minCount int) map[string]string {
	errs := map[string]string{}
	if len(rules) == 0 {
		errs["rules"] = "required"
	}
	if len(rules) > maxTestRules {
		errs["rules"] = "too_long"
		return errs
	}
	seen := map[int64]bool{}
	for i, r := range rules {
		switch {
		case r.TopicID < 1:
			errs[ruleField(i, "topic_id")] = "required"
		case seen[r.TopicID]:
			errs[ruleField(i, "topic_id")] = "duplicate"
		}
		seen[r.TopicID] = true
		if r.QuestionCount < minCount || r.QuestionCount > maxRuleQuestions {
			errs[ruleField(i, "question_count")] = "invalid"
		}
	}
	return errs
}

// checkList проверяет набор без обращения к базе и подставляет число выдаваемых: без него —
// весь набор (FR-T-9).
func checkList(ids []int64, count *int) (*int, map[string]string) {
	errs := map[string]string{}
	switch {
	case len(ids) == 0:
		errs["question_ids"] = "required"
	case len(ids) > maxListQuestions:
		errs["question_ids"] = "too_long"
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			errs["question_ids"] = "duplicate"
		}
		seen[id] = true
	}
	if count == nil {
		all := len(ids)
		count = &all
	} else if *count < 1 || (len(ids) > 0 && *count > len(ids)) {
		errs["list_count"] = "invalid"
	}
	return count, errs
}

// listCounts — сколько вопросов набора можно выдать на каждом языке; without — считать
// отсутствующими (что будет после их отключения).
func listCounts(list []repo.ListQuestion, without []int64) repo.PoolCounts {
	var c repo.PoolCounts
	for _, q := range list {
		if q.Problem != nil || slices.Contains(without, q.ID) {
			continue
		}
		if q.Text != nil {
			c.RU++
		}
		if q.TextKK != nil {
			c.KK++
		}
	}
	return c
}

// listShortages — нехватка вопросов набора по языкам тестирования; Rule = -1: правила нет.
func listShortages(f repo.TestFields, counts repo.PoolCounts) []Shortage {
	take := *f.ListCount
	out := shortages(f, []repo.TestRule{{}}, []int{take}, repo.Pool{Rules: []repo.PoolCounts{counts}})
	for i := range out {
		out[i].Rule = -1
	}
	return out
}

// neededByRule — сколько разных вопросов должно найтись среди кандидатов каждого правила.
// Вопросы в попытке не повторяются (FR-T-5), поэтому правило по теме с подтемами делит их с
// правилами по её подтемам, и ему нужно покрыть и их. paths[i] — темы от корня до темы
// правила i включительно.
//
// Наборы кандидатов вложены или не пересекаются (темы — дерево), поэтому проверки «нужно не
// больше, чем есть» по каждому правилу достаточно, чтобы вопросов хватило всем правилам сразу.
func neededByRule(rules []repo.TestRule, paths [][]int64) []int {
	needed := make([]int, len(rules))
	for i, outer := range rules {
		needed[i] = outer.QuestionCount
		if !outer.IncludeSubtopics {
			continue
		}
		for j, inner := range rules {
			if i != j && slices.Contains(paths[j], outer.TopicID) {
				needed[i] += inner.QuestionCount
			}
		}
	}
	return needed
}

// Shortage — по правилу на языке тестирования вопросов меньше, чем нужно (FR-T-4).
type Shortage struct {
	Rule      int    `json:"rule"` // номер правила с нуля
	TopicID   int64  `json:"topic_id"`
	Lang      string `json:"lang"`
	Needed    int    `json:"needed"`
	Available int    `json:"available"`
}

// shortages — нехватка по всем отмеченным языкам.
func shortages(f repo.TestFields, rules []repo.TestRule, needed []int, pool repo.Pool) []Shortage {
	var out []Shortage
	for _, l := range []struct {
		lang    string
		checked bool
		count   func(repo.PoolCounts) int
	}{
		{"ru", f.LangRU, func(c repo.PoolCounts) int { return c.RU }},
		{"kk", f.LangKK, func(c repo.PoolCounts) int { return c.KK }},
	} {
		if !l.checked {
			continue
		}
		for i, r := range rules {
			if have := l.count(pool.Rules[i]); have < needed[i] {
				out = append(out, Shortage{Rule: i, TopicID: r.TopicID, Lang: l.lang, Needed: needed[i], Available: have})
			}
		}
	}
	return out
}

// copyName добавляет пометку копии к названию, не выходя за maxTestName символов.
func copyName(name *string, suffix string) *string {
	if name == nil {
		return nil
	}
	r := []rune(*name)
	if room := maxTestName - len([]rune(suffix)); len(r) > room {
		r = r[:room]
	}
	out := string(r) + suffix
	return &out
}
