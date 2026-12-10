package service

import (
	"slices"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// FR-RJ-1, FR-AN-3: сводка по тестированиям и итог.
func TestAggregateStats(t *testing.T) {
	a := func(test int64, project string, started, finished, passed bool, annulled int) repo.StatsAssignment {
		return repo.StatsAssignment{TestID: test, TestName: ptr("Тест"), ProjectID: 1, ProjectName: project,
			Started: started, Finished: finished, Passed: passed, Annulled: annulled}
	}
	assignments := []repo.StatsAssignment{
		a(2, "Б", true, true, true, 0),
		a(2, "Б", true, true, false, 1),
		a(2, "Б", false, false, false, 0),
		a(1, "А", true, false, false, 0),
	}
	scores := []repo.StatsScore{{TestID: 2, Percent: 10000}, {TestID: 2, Percent: 5000}, {TestID: 2, Percent: 2550}}
	tests, total := aggregateStats(assignments, scores)
	if len(tests) != 2 || tests[0].TestID != 1 || tests[1].TestID != 2 {
		t.Fatalf("порядок по проекту: %+v", tests)
	}
	s := tests[1]
	if s.Assigned != 3 || s.Started != 2 || s.Finished != 2 || s.Passed != 1 || s.Annulled != 1 || s.Attempts != 3 {
		t.Errorf("счётчики: %+v", s)
	}
	if *s.Mean != 5850 || *s.Median != 5000 {
		t.Errorf("среднее %d, медиана %d", *s.Mean, *s.Median)
	}
	if s.Distribution[9] != 1 || s.Distribution[5] != 1 || s.Distribution[2] != 1 {
		t.Errorf("распределение: %v", s.Distribution)
	}
	if tests[0].Mean != nil || tests[0].Attempts != 0 {
		t.Errorf("без завершённых попыток среднего нет: %+v", tests[0])
	}
	if total.Assigned != 4 || total.Started != 3 || total.Passed != 1 || total.TestID != 0 || *total.Median != 5000 {
		t.Errorf("итог: %+v", total)
	}
}

func TestFillScoresMedianEven(t *testing.T) {
	var s TestStats
	fillScores(&s, []int64{4000, 1000, 2001, 9000})
	if *s.Median != 3001 || *s.Mean != 4000 {
		t.Errorf("медиана %d, среднее %d", *s.Median, *s.Mean)
	}
	if bucket(-5) != 0 || bucket(999) != 0 || bucket(1000) != 1 || bucket(9999) != 9 || bucket(10000) != 9 {
		t.Error("границы столбцов распределения")
	}
}

// FR-RJ-5: самые трудные вопросы — первыми.
func TestSortQuestionStats(t *testing.T) {
	list := []repo.QuestionStat{
		{QuestionID: 1, Weight: 100, Issued: 2, ScoreSum: 200},
		{QuestionID: 2, Weight: 200, Issued: 2, ScoreSum: 100},
		{QuestionID: 3, Weight: 100, Issued: 0},
		{QuestionID: 4, Weight: 100, Issued: 4, ScoreSum: 100},
	}
	sortQuestionStats(list)
	var got []int64
	for _, s := range list {
		got = append(got, s.QuestionID)
	}
	if want := []int64{3, 2, 4, 1}; !slices.Equal(got, want) {
		t.Errorf("порядок %v, нужен %v", got, want)
	}
}
