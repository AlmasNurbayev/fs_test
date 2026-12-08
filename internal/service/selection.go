package service

import (
	"math/rand/v2"
	"slices"
)

// RuleCandidates — правило отбора: сколько взять и из каких вопросов (разд. 5 DB_SCHEMA.md).
type RuleCandidates struct {
	Count      int
	Candidates []int64
}

// NotEnoughError — правилу не хватило вопросов (FR-T-4); Rule — его номер с нуля.
type NotEnoughError struct{ Rule int }

func (e NotEnoughError) Error() string {
	return "не хватает вопросов правилу отбора"
}

// SelectQuestions выбирает вопросы попытки случайно и без повторов (FR-T-5). shuffle —
// перемешать порядок вопросов (FR-T-7), иначе они идут по правилам, а внутри правила — в
// порядке кандидатов (у набора конкретных вопросов это порядок набора, FR-T-9).
//
// Наборы кандидатов двух правил либо вложены один в другой (тема с подтемами и её подтема),
// либо не пересекаются, поэтому правила обрабатываются от меньшего набора к большему: верхнее
// правило не расходует вопросы, которые нужны подтеме (решение 87).
func SelectQuestions(rules []RuleCandidates, shuffle bool, r *rand.Rand) ([]int64, error) {
	order := make([]int, len(rules))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(rules[a].Candidates) - len(rules[b].Candidates) })

	taken := map[int64]bool{}
	picked := make([][]int64, len(rules))
	for _, i := range order {
		var free []int64
		for _, id := range rules[i].Candidates {
			if !taken[id] {
				free = append(free, id)
			}
		}
		if len(free) < rules[i].Count {
			return nil, NotEnoughError{Rule: i}
		}
		r.Shuffle(len(free), func(a, b int) { free[a], free[b] = free[b], free[a] })
		chosen := map[int64]bool{}
		for _, id := range free[:rules[i].Count] {
			chosen[id], taken[id] = true, true
		}
		for _, id := range rules[i].Candidates {
			if chosen[id] {
				picked[i] = append(picked[i], id)
			}
		}
	}
	out := slices.Concat(picked...)
	if shuffle {
		r.Shuffle(len(out), func(a, b int) { out[a], out[b] = out[b], out[a] })
	}
	return out, nil
}
