package service

import (
	"cmp"
	"slices"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Buckets — столбцы распределения результатов: по 10 % (0–9, 10–19, …, 90–100).
const Buckets = 10

// TestStats — сводка по тестированию (FR-RJ-1). Счётчики — по назначениям: назначено, начали,
// завершили, сдали; аннулировано — попыток. Средний и медианный результат и распределение —
// в процентах по действительным завершённым попыткам (FR-AN-3, решение 116); проценты — в
// сотых долях, nil — завершённых попыток нет.
type TestStats struct {
	TestID       int64 // 0 — итог по всем тестированиям
	TestName     *string
	TestNameKK   *string
	ProjectID    int64
	ProjectName  string
	Assigned     int
	Started      int
	Finished     int
	Passed       int
	Annulled     int
	Attempts     int // действительных завершённых попыток
	Mean         *int64
	Median       *int64
	Distribution [Buckets]int
}

// aggregateStats сводит назначения и проценты по тестированиям и в итог. Тестирования —
// по проекту и названию.
func aggregateStats(assignments []repo.StatsAssignment, scores []repo.StatsScore) ([]TestStats, TestStats) {
	byTest := map[int64]*TestStats{}
	var order []*TestStats
	total := TestStats{}
	for _, a := range assignments {
		s := byTest[a.TestID]
		if s == nil {
			s = &TestStats{TestID: a.TestID, TestName: a.TestName, TestNameKK: a.TestNameKK, ProjectID: a.ProjectID, ProjectName: a.ProjectName}
			byTest[a.TestID] = s
			order = append(order, s)
		}
		for _, x := range []*TestStats{s, &total} {
			x.Assigned++
			x.Started += b2i(a.Started)
			x.Finished += b2i(a.Finished)
			x.Passed += b2i(a.Passed)
			x.Annulled += a.Annulled
		}
	}
	percents := map[int64][]int64{}
	var all []int64
	for _, sc := range scores {
		percents[sc.TestID] = append(percents[sc.TestID], sc.Percent)
		all = append(all, sc.Percent)
	}
	for _, s := range order {
		fillScores(s, percents[s.TestID])
	}
	fillScores(&total, all)

	slices.SortFunc(order, func(a, b *TestStats) int {
		return cmp.Or(cmp.Compare(a.ProjectName, b.ProjectName), cmp.Compare(testName(a), testName(b)), cmp.Compare(a.TestID, b.TestID))
	})
	out := make([]TestStats, len(order))
	for i, s := range order {
		out[i] = *s
	}
	return out, total
}

func testName(s *TestStats) string {
	if s.TestName != nil {
		return *s.TestName
	}
	if s.TestNameKK != nil {
		return *s.TestNameKK
	}
	return ""
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fillScores — среднее, медиана и распределение процентов (в сотых долях).
func fillScores(s *TestStats, percents []int64) {
	s.Attempts = len(percents)
	if len(percents) == 0 {
		return
	}
	sorted := slices.Sorted(slices.Values(percents))
	var sum int64
	for _, p := range sorted {
		sum += p
		s.Distribution[bucket(p)]++
	}
	n := int64(len(sorted))
	mean := (sum + n/2) / n
	median := sorted[n/2]
	if n%2 == 0 {
		median = (sorted[n/2-1] + sorted[n/2] + 1) / 2
	}
	s.Mean, s.Median = &mean, &median
}

// bucket — столбец распределения: 100 % попадает в последний.
func bucket(percent int64) int {
	return min(max(int(percent/1000), 0), Buckets-1)
}

// sortQuestionStats — сначала самые трудные: по доле набранных баллов, затем по номеру вопроса.
func sortQuestionStats(list []repo.QuestionStat) {
	share := func(s repo.QuestionStat) float64 {
		if s.Issued == 0 || s.Weight == 0 {
			return 0
		}
		return float64(s.ScoreSum) / float64(s.Weight*int64(s.Issued))
	}
	slices.SortStableFunc(list, func(a, b repo.QuestionStat) int {
		return cmp.Or(cmp.Compare(share(a), share(b)), cmp.Compare(a.QuestionID, b.QuestionID))
	})
}
