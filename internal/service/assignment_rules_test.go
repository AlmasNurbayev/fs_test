package service

import (
	"maps"
	"testing"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// 08.12.2026 12:00 UTC = 17:00 в Алматы.
var assignNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func TestNormalizeAssignment(t *testing.T) {
	base := AssignmentInput{ExamineeIDs: []int64{1}, EndsAt: "2026-12-20T18:00", TimeZone: "Asia/Almaty", AccessMethod: AccessPassword}
	text := func(s string) *string { return &s }
	number := func(n int) *int { return &n }

	terms, errs := normalizeAssignment(base, 3, assignNow)
	if len(errs) != 0 || terms.MaxAttempts != 3 {
		t.Fatalf("обычное назначение: %v %+v", errs, terms)
	}
	// Срок — местное время выбранного пояса (FR-AS-2).
	if want := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC); !terms.EndsAt.Equal(want) {
		t.Fatalf("срок в UTC: %v, ожидалось %v", terms.EndsAt.UTC(), want)
	}

	// По ссылке — одна попытка, сколько бы ни было в тестировании (решение 93).
	link := base
	link.AccessMethod = AccessLink
	if terms, errs = normalizeAssignment(link, 3, assignNow); len(errs) != 0 || terms.MaxAttempts != 1 {
		t.Fatalf("по ссылке: %v %+v", errs, terms)
	}

	for name, c := range map[string]struct {
		change func(*AssignmentInput)
		want   map[string]string
	}{
		"никого":                {func(in *AssignmentInput) { in.ExamineeIDs = nil }, map[string]string{"examinee_ids": "required"}},
		"повтор":                {func(in *AssignmentInput) { in.ExamineeIDs = []int64{1, 1} }, map[string]string{"examinee_ids": "invalid"}},
		"нет такого пояса":      {func(in *AssignmentInput) { in.TimeZone = "Mars/Olympus" }, map[string]string{"time_zone": "invalid"}},
		"пояс сервера":          {func(in *AssignmentInput) { in.TimeZone = "Local" }, map[string]string{"time_zone": "invalid"}},
		"без срока":             {func(in *AssignmentInput) { in.EndsAt = "" }, map[string]string{"ends_at": "required"}},
		"срок в прошлом":        {func(in *AssignmentInput) { in.EndsAt = "2026-12-08T16:59" }, map[string]string{"ends_at": "past"}},
		"начало после срока":    {func(in *AssignmentInput) { in.StartsAt = text("2026-12-20T18:00") }, map[string]string{"starts_at": "after_end"}},
		"способ":                {func(in *AssignmentInput) { in.AccessMethod = "sms" }, map[string]string{"access_method": "invalid"}},
		"ноль попыток":          {func(in *AssignmentInput) { in.MaxAttempts = number(0) }, map[string]string{"max_attempts": "invalid"}},
		"две попытки по ссылке": {func(in *AssignmentInput) { in.AccessMethod, in.MaxAttempts = AccessLink, number(2) }, map[string]string{"max_attempts": "link_single"}},
	} {
		in := base
		c.change(&in)
		if _, errs := normalizeAssignment(in, 1, assignNow); !maps.Equal(errs, c.want) {
			t.Errorf("%s: %v, ожидалось %v", name, errs, c.want)
		}
	}
}

func TestAssignmentProblem(t *testing.T) {
	later := assignNow.Add(48 * time.Hour)
	ok := repo.Assignment{
		AccessMethod: AccessLink, MaxAttempts: 1, EndsAt: assignNow.Add(24 * time.Hour), ProjectActive: true, TestStatus: TestPublished,
	}
	with := func(change func(*repo.Assignment)) repo.Assignment {
		a := ok
		change(&a)
		return a
	}
	revoked := with(func(a *repo.Assignment) { a.RevokedAt = &assignNow })
	used := with(func(a *repo.Assignment) { a.UsedAttempts = 1 })
	running := with(func(a *repo.Assignment) { a.UsedAttempts, a.InProgress = 1, true })
	expired := with(func(a *repo.Assignment) { a.EndsAt = assignNow })
	archived := with(func(a *repo.Assignment) { a.ProjectActive = false })
	archivedTest := with(func(a *repo.Assignment) { a.TestStatus = TestArchived })

	for _, c := range []struct {
		action string
		a      repo.Assignment
		want   string
	}{
		{actionRevoke, ok, ""}, {actionRevoke, revoked, ""}, {actionRevoke, running, ""},
		{actionRevoke, used, "finished"}, {actionRevoke, archived, ""}, // отзыв доступен и в архиве
		{actionExtend, ok, ""}, {actionExtend, expired, ""}, {actionExtend, running, ""},
		{actionExtend, revoked, "revoked"}, {actionExtend, archived, "project_archived"},
		{actionExtend, archivedTest, "test_archived"},
		{actionExtend, with(func(a *repo.Assignment) { a.EndsAt = later }), "ends_not_later"},
		{actionExtend, with(func(a *repo.Assignment) { a.AssignedAgain = true }), "assigned_again"},
		{actionExtra, used, ""}, {actionExtra, ok, "attempts_left"}, {actionExtra, running, "attempts_left"},
		{actionExtra, with(func(a *repo.Assignment) { a.UsedAttempts, a.EndsAt = 1, assignNow }), "expired"},
		{actionExtra, with(func(a *repo.Assignment) { a.UsedAttempts, a.MaxAttempts = 100, 100 }), "too_many_attempts"},
		{actionExtra, archived, "project_archived"},
		{actionNewLink, ok, ""}, {actionNewLink, used, "no_attempts"}, {actionNewLink, running, "in_progress"},
		{actionNewLink, expired, "expired"}, {actionNewLink, archivedTest, "test_archived"},
		{actionNewLink, with(func(a *repo.Assignment) { a.AccessMethod = AccessPassword }), "not_link"},
		{actionRevokeLink, ok, ""}, {actionRevokeLink, archived, ""}, {actionRevokeLink, running, "in_progress"},
	} {
		if got := assignmentProblem(c.action, c.a, later, assignNow); got != c.want {
			t.Errorf("%s %+v: %q, ожидалось %q", c.action, c.a, got, c.want)
		}
	}
}
