package service

import (
	crand "crypto/rand"
	"math/rand/v2"
	"slices"
	"time"
)

// Правила попытки: сроки, варианты ответа и баллы (разд. 4.7, 4.9). HTTP и базы здесь нет.

// Состояния попытки и причины её завершения.
const (
	AttemptInProgress = "in_progress"
	AttemptFinished   = "finished"

	FinishUser    = "user"
	FinishTimeout = "timeout"
	FinishAdmin   = "admin"
)

// Статусы вопроса в попытке (FR-AC-2).
const (
	QuestionNotIssued = "not_issued"
	QuestionIssued    = "issued"
	QuestionAnswered  = "answered"
	QuestionSkipped   = "skipped"
)

// Что тестируемый видит после попытки (FR-T-10).
const (
	ResultNone          = "none"
	ResultReview        = "review"
	ResultReviewAnswers = "review_with_answers"
)

// linkResultWindow — сколько после завершения попытки (и после её дедлайна) живёт сессия по
// ссылке, чтобы тестируемый посмотрел результат (FR-AU-2, решения 96, 119). Бездействие эту
// сессию не гасит, абсолютный срок сессии (session_max_hours) — да.
const linkResultWindow = 24 * time.Hour

// attemptDeadline — min(старт + лимит времени, срок назначения) (FR-AS-2).
func attemptDeadline(start time.Time, limitSec *int, ends time.Time) time.Time {
	if limitSec != nil {
		if d := start.Add(time.Duration(*limitSec) * time.Second); d.Before(ends) {
			return d
		}
	}
	return ends
}

// overdue — время вышло с учётом допуска на сетевую задержку (FR-AC-3).
func overdue(now, deadline time.Time, grace time.Duration) bool {
	return now.After(deadline.Add(grace))
}

// closing — чем и каким временем завершается попытка: после дедлайна это всегда «по
// времени», кто бы ни пришёл первым; временем окончания не может быть время после дедлайна.
func closing(reason string, now, deadline time.Time, grace time.Duration) (string, time.Time) {
	if overdue(now, deadline, grace) {
		return FinishTimeout, deadline
	}
	if now.After(deadline) {
		return reason, deadline
	}
	return reason, now
}

// selectedOptions переводит ключи попытки в ID вариантов; "" — ключи годятся, иначе код
// ошибки поля keys. order и keys — параллельные массивы вопроса попытки (FR-AC-4).
func selectedOptions(qtype string, order []int64, keys, chosen []string) ([]int64, string) {
	if qtype == QuestionSingle && len(chosen) > 1 {
		return nil, "single"
	}
	out := make([]int64, 0, len(chosen))
	seen := map[string]bool{}
	for _, k := range chosen {
		i := slices.Index(keys, k)
		if i < 0 || seen[k] {
			return nil, "invalid"
		}
		seen[k] = true
		out = append(out, order[i])
	}
	return out, ""
}

// optionKeys — ключи вариантов, действующие только в этой попытке: по ним не восстановить
// ни ID, ни исходный порядок вариантов (FR-AC-4).
func optionKeys(n int, r *rand.Rand) []string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz234567"
	out := make([]string, 0, n)
	for len(out) < n {
		var b [6]byte
		for i := range b {
			b[i] = alphabet[r.IntN(len(alphabet))]
		}
		if k := string(b[:]); !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// newRand — непредсказуемый источник для отбора вопросов и перемешивания.
func newRand() *rand.Rand {
	var seed [32]byte
	_, _ = crand.Read(seed[:])             //nolint:errcheck // crypto/rand.Read не возвращает ошибок
	return rand.New(rand.NewChaCha8(seed)) //nolint:gosec // G404: ChaCha8 с зерном из crypto/rand
}

// Все баллы и проценты считаются в сотых долях целыми числами: в базе они numeric(…,2),
// а сумма чисел с плавающей точкой не равна им точно.

// questionScore — полный вес, только если выбраны все правильные варианты и ни одного
// неправильного, иначе 0; без ответа — 0 (FR-SC-1, FR-SC-2, FR-SC-4).
func questionScore(correct, selected []int64, weight int64) int64 {
	if len(selected) == 0 || len(selected) != len(correct) {
		return 0
	}
	for _, id := range selected {
		if !slices.Contains(correct, id) {
			return 0
		}
	}
	return weight
}

// Totals — итог попытки (FR-SC-5), всё в сотых долях.
type Totals struct {
	Score   int64
	Max     int64
	Percent int64
	Passed  bool
}

// totals складывает баллы вопросов. Процент округляется вниз, поэтому проходной балл не
// засчитывается за счёт округления.
func totals(scores, weights []int64, passMode string, passScore int64) Totals {
	var t Totals
	for i := range weights {
		t.Score += scores[i]
		t.Max += weights[i]
	}
	if t.Max > 0 {
		t.Percent = t.Score * 100 * 100 / t.Max
	}
	if passMode == "points" {
		t.Passed = t.Score >= passScore
	} else {
		t.Passed = t.Percent >= passScore
	}
	return t
}
