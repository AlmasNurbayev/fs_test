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
