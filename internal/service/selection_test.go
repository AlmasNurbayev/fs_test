package service

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
)

// FR-T-5, FR-T-7, решение 87: без повторов, по числу из каждого правила, вложенные правила.
func TestSelectQuestions(t *testing.T) {
	rng := func(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed)) }
	// Тема с подтемами берёт 3 из шести, из них вопросы 4–6 — подтема, где нужны все три.
	rules := []RuleCandidates{
		{Count: 3, Candidates: []int64{1, 2, 3, 4, 5, 6}},
		{Count: 3, Candidates: []int64{4, 5, 6}},
		{Count: 1, Candidates: []int64{7, 8}},
	}
	for seed := range uint64(50) {
		got, err := SelectQuestions(rules, false, rng(seed))
		if err != nil {
			t.Fatal(err)
		}
		sorted := slices.Sorted(slices.Values(got))
		if len(slices.Compact(slices.Clone(sorted))) != 7 {
			t.Fatalf("повторы или не то число вопросов: %v", got)
		}
		// Без перемешивания вопросы идут по правилам.
		top, sub := slices.Sorted(slices.Values(got[:3])), slices.Sorted(slices.Values(got[3:6]))
		if !slices.Equal(top, []int64{1, 2, 3}) || !slices.Equal(sub, []int64{4, 5, 6}) || got[6] < 7 {
			t.Fatalf("распределение по правилам: %v", got)
		}
	}

	// Выбор случаен, а перемешивание меняет порядок правил.
	seen := map[int64]bool{}
	mixed := false
	for seed := range uint64(50) {
		got, err := SelectQuestions(rules, true, rng(seed))
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range got {
			seen[id] = true
		}
		mixed = mixed || got[6] < 7
	}
	if !seen[7] || !seen[8] || !mixed {
		t.Fatalf("нет случайности: %v, перемешано: %v", seen, mixed)
	}

	// Нехватка: у второго правила двух вопросов на трёх не набрать.
	_, err := SelectQuestions([]RuleCandidates{{Count: 1, Candidates: []int64{1}}, {Count: 3, Candidates: []int64{2, 3}}}, false, rng(1))
	var short NotEnoughError
	if !errors.As(err, &short) || short.Rule != 1 {
		t.Fatalf("ожидалась нехватка у правила 1: %v", err)
	}
}

// FR-T-9: из набора берётся N случайных; без перемешивания — в порядке набора, при N, равном
// размеру набора, — все.
func TestSelectFromList(t *testing.T) {
	set := []int64{9, 3, 7, 1, 5}
	pick := func(count int, seed uint64) []int64 {
		got, err := SelectQuestions([]RuleCandidates{{Count: count, Candidates: set}}, false, rand.New(rand.NewPCG(seed, seed)))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := pick(5, 1); !slices.Equal(got, set) {
		t.Fatalf("весь набор по порядку: %v", got)
	}
	seen := map[int64]bool{}
	for seed := range uint64(50) {
		got := pick(2, seed)
		first, second := slices.Index(set, got[0]), slices.Index(set, got[1])
		if len(got) != 2 || first >= second {
			t.Fatalf("порядок набора: %v", got)
		}
		seen[got[0]], seen[got[1]] = true, true
	}
	if len(seen) != len(set) {
		t.Fatalf("выбор не случаен: %v", seen)
	}
}
