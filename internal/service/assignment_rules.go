package service

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Способ доступа тестируемого (FR-AS-2).
const (
	AccessPassword = "password"
	AccessLink     = "link"
)

const (
	maxAssignmentBatch  = 500 // сотрудников и назначений за один запрос
	maxCandidates       = 5000
	maxAttemptsTotal    = 100
	maxTrainingGroupLen = 200
	maxCommentLen       = 2000
	// localTimeLayout — дата и время без пояса: пояс передаётся отдельно (FR-AS-2).
	localTimeLayout = "2006-01-02T15:04"
)

// AssignmentInput — параметры назначения; время — местное в поясе TimeZone.
type AssignmentInput struct {
	TestID        int64
	ExamineeIDs   []int64
	StartsAt      *string
	EndsAt        string
	TimeZone      string
	AccessMethod  string
	MaxAttempts   *int // nil — как в тестировании; по ссылке всегда 1
	TrainingGroup *string
	Comment       *string
	// Publish — назначить черновик, опубликовав его в той же транзакции (решение 127).
	Publish bool
}

// assignmentTerms — проверенные параметры назначения.
type assignmentTerms struct {
	StartsAt      *time.Time
	EndsAt        time.Time
	MaxAttempts   int
	TrainingGroup *string
	Comment       *string
}

// loadZone — пояс по IANA-имени. «Local» и пустое имя означали бы пояс сервера.
func loadZone(name string) (*time.Location, bool) {
	if name == "" || name == "Local" {
		return nil, false
	}
	loc, err := time.LoadLocation(name)
	return loc, err == nil
}

// parseDeadline — местное время в поясе; код ошибки поля: required, invalid или past.
func parseDeadline(value string, loc *time.Location, now time.Time) (time.Time, string) {
	if value == "" {
		return time.Time{}, "required"
	}
	t, err := time.ParseInLocation(localTimeLayout, value, loc)
	if err != nil {
		return time.Time{}, "invalid"
	}
	if !t.After(now) {
		return t, "past"
	}
	return t, ""
}

// checkIDs — непустой список без повторов, не длиннее пачки.
func checkIDs(ids []int64) string {
	switch {
	case len(ids) == 0:
		return "required"
	case len(ids) > maxAssignmentBatch:
		return "too_long"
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

func trimmed(s *string, limit int) (*string, string) {
	if s == nil {
		return nil, ""
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, ""
	}
	if utf8.RuneCountInString(v) > limit {
		return nil, "too_long"
	}
	return &v, ""
}

// normalizeAssignment проверяет параметры (FR-AS-2); testAttempts — число попыток из
// тестирования. Возвращает ошибки по полям.
func normalizeAssignment(in AssignmentInput, testAttempts int, now time.Time) (assignmentTerms, map[string]string) {
	var out assignmentTerms
	errs := map[string]string{}
	set := func(field, code string) {
		if code != "" {
			errs[field] = code
		}
	}
	set("examinee_ids", checkIDs(in.ExamineeIDs))

	loc, ok := loadZone(in.TimeZone)
	if !ok {
		set("time_zone", "invalid")
		loc = time.UTC
	}
	ends, code := parseDeadline(in.EndsAt, loc, now)
	set("ends_at", code)
	out.EndsAt = ends
	if in.StartsAt != nil && *in.StartsAt != "" {
		starts, err := time.ParseInLocation(localTimeLayout, *in.StartsAt, loc)
		switch {
		case err != nil:
			set("starts_at", "invalid")
		case errs["ends_at"] == "" && !starts.Before(ends):
			set("starts_at", "after_end")
		}
		out.StartsAt = &starts
	}

	switch in.AccessMethod {
	case AccessPassword:
		out.MaxAttempts = testAttempts
		if in.MaxAttempts != nil {
			out.MaxAttempts = *in.MaxAttempts
		}
		if out.MaxAttempts < 1 || out.MaxAttempts > maxAttemptsTotal {
			set("max_attempts", "invalid")
		}
	case AccessLink:
		// Одна ссылка — одна попытка; пересдача — новой ссылкой (решение 93).
		out.MaxAttempts = 1
		if in.MaxAttempts != nil && *in.MaxAttempts != 1 {
			set("max_attempts", "link_single")
		}
	default:
		set("access_method", "invalid")
	}

	out.TrainingGroup, code = trimmed(in.TrainingGroup, maxTrainingGroupLen)
	set("training_group", code)
	out.Comment, code = trimmed(in.Comment, maxCommentLen)
	set("comment", code)
	return out, errs
}

// Действия над выданными назначениями (FR-AS-6, FR-AS-7).
const (
	actionRevoke     = "revoke"
	actionExtend     = "extend"
	actionExtra      = "extra_attempt"
	actionNewLink    = "new_link"
	actionRevokeLink = "revoke_link"
)

// assignmentProblem — почему действие с назначением невозможно; пусто — возможно.
// newEnds — только для продления.
func assignmentProblem(action string, a repo.Assignment, newEnds, now time.Time) string {
	// Отзыв доступен и в архиве (решение 81).
	switch action {
	case actionRevoke:
		if a.RevokedAt == nil && !a.InProgress && a.AttemptsLeft() == 0 {
			return "finished" // отзывать нечего, результат уже есть
		}
		return ""
	case actionRevokeLink:
		switch {
		case a.AccessMethod != AccessLink:
			return "not_link"
		case a.InProgress:
			return "in_progress"
		}
		return ""
	}

	switch {
	case a.RevokedAt != nil:
		return "revoked"
	case !a.ProjectActive:
		return "project_archived"
	case a.TestStatus == TestArchived:
		return "test_archived"
	}
	switch action {
	case actionExtend:
		switch {
		case !newEnds.After(a.EndsAt):
			return "ends_not_later"
		case a.AssignedAgain:
			return "assigned_again"
		}
	case actionExtra:
		switch {
		case !a.EndsAt.After(now):
			return "expired"
		case a.InProgress || a.AttemptsLeft() > 0:
			return "attempts_left"
		case a.MaxAttempts+a.ExtraAttempts >= maxAttemptsTotal:
			return "too_many_attempts"
		}
	case actionNewLink:
		switch {
		case a.AccessMethod != AccessLink:
			return "not_link"
		case !a.EndsAt.After(now):
			return "expired"
		case a.InProgress:
			return "in_progress"
		case a.AttemptsLeft() == 0:
			return "no_attempts"
		}
	}
	return ""
}
