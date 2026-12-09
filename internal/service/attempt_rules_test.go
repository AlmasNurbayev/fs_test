package service

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// FR-AS-2: окончание попытки — min(старт + лимит, срок назначения).
func TestAttemptDeadline(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	ends := start.Add(time.Hour)
	limit := func(sec int) *int { return &sec }
	for _, x := range []struct {
		limit *int
		want  time.Time
	}{
		{nil, ends},
		{limit(600), start.Add(10 * time.Minute)},
		{limit(7200), ends},
	} {
		if got := attemptDeadline(start, x.limit, ends); !got.Equal(x.want) {
			t.Errorf("лимит %v: %v", x.limit, got)
		}
	}
}

// FR-AC-3, FR-AC-6: после дедлайна с допуском — только «по времени», временем дедлайна.
func TestClosing(t *testing.T) {
	deadline := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	grace := 2 * time.Second
	for _, x := range []struct {
		reason string
		after  time.Duration
		want   string
		at     time.Duration
	}{
		{FinishUser, -time.Minute, FinishUser, -time.Minute},
		{FinishUser, time.Second, FinishUser, 0},
		{FinishUser, grace, FinishUser, 0},
		{FinishUser, grace + time.Millisecond, FinishTimeout, 0},
		{FinishAdmin, time.Hour, FinishTimeout, 0},
		{FinishAdmin, -time.Second, FinishAdmin, -time.Second},
	} {
		reason, at := closing(x.reason, deadline.Add(x.after), deadline, grace)
		if reason != x.want || !at.Equal(deadline.Add(x.at)) {
			t.Errorf("%s %v: %s %v", x.reason, x.after, reason, at.Sub(deadline))
		}
	}
}

// FR-AC-4: принимаются только ключи этого вопроса, у одиночного выбора — не больше одного.
func TestSelectedOptions(t *testing.T) {
	order, keys := []int64{30, 10, 20}, []string{"aa", "bb", "cc"}
	for _, x := range []struct {
		qtype  string
		chosen []string
		want   []int64
		code   string
	}{
		{QuestionSingle, []string{"bb"}, []int64{10}, ""},
		{QuestionSingle, nil, []int64{}, ""},
		{QuestionSingle, []string{"aa", "bb"}, nil, "single"},
		{QuestionMulti, []string{"cc", "aa"}, []int64{20, 30}, ""},
		{QuestionMulti, []string{"aa", "aa"}, nil, "invalid"},
		{QuestionMulti, []string{"zz"}, nil, "invalid"},
		{QuestionMulti, []string{"10"}, nil, "invalid"}, // ID варианта — не ключ
	} {
		got, code := selectedOptions(x.qtype, order, keys, x.chosen)
		if code != x.code || !slices.Equal(got, x.want) {
			t.Errorf("%s %v: %v %q", x.qtype, x.chosen, got, code)
		}
	}
}

func TestOptionKeys(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	keys := optionKeys(10, r)
	sorted := slices.Clone(keys)
	slices.Sort(sorted)
	if len(keys) != 10 || len(slices.Compact(sorted)) != 10 || slices.IsSorted(keys) {
		t.Fatalf("ключи: %v", keys)
	}
	if slices.Equal(keys, optionKeys(10, newRand())) {
		t.Fatal("ключи повторяются")
	}
}

// FR-SC-1, FR-SC-2, FR-SC-4.
func TestQuestionScore(t *testing.T) {
	correct := []int64{1, 2}
	for _, x := range []struct {
		selected []int64
		want     int64
	}{
		{[]int64{2, 1}, 250},
		{[]int64{1}, 0},
		{[]int64{1, 2, 3}, 0},
		{[]int64{1, 3}, 0},
		{nil, 0},
	} {
		if got := questionScore(correct, x.selected, 250); got != x.want {
			t.Errorf("%v: %d", x.selected, got)
		}
	}
}

// FR-SC-5: процент — вниз до сотых, порог не берётся округлением.
func TestTotals(t *testing.T) {
	weights := []int64{100, 100, 100}
	got := totals([]int64{100, 100, 0}, weights, "percent", 6666)
	if got != (Totals{Score: 200, Max: 300, Percent: 6666, Passed: true}) {
		t.Errorf("процент: %+v", got)
	}
	if totals([]int64{100, 100, 0}, weights, "percent", 6667).Passed {
		t.Error("порог взят округлением")
	}
	if !totals([]int64{100, 100, 100}, weights, "percent", 10000).Passed {
		t.Error("всё верно, а не сдано")
	}
	if got := totals([]int64{250, 0}, []int64{250, 100}, "points", 250); !got.Passed || got.Percent != 7142 {
		t.Errorf("баллы: %+v", got)
	}
	if totals([]int64{0, 100}, []int64{250, 100}, "points", 250).Passed {
		t.Error("баллов не хватает")
	}
}
