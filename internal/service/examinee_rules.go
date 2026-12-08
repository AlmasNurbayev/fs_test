package service

import (
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// linkError — почему по ссылке войти нельзя; nil — можно (FR-AS-4). Чужую, отозванную,
// использованную и ссылку заблокированного сотрудника не различаем.
func linkError(t repo.LinkTarget, now time.Time) error {
	switch {
	case t.Revoked || t.Used || !t.Active:
		return apierr.ErrLinkInvalid
	case !now.Before(t.EndsAt):
		return apierr.ErrLinkExpired
	case t.StartsAt != nil && now.Before(*t.StartsAt):
		return apierr.ErrLinkNotStarted.WithDetails(map[string]any{"starts_at": t.StartsAt.UTC(), "time_zone": t.TimeZone})
	}
	return nil
}

// Состояния назначения у тестируемого (FR-AT-1). Пройдено или нет, здесь не говорится:
// что показывать после попытки, решает настройка тестирования (FR-T-10).
const (
	MyUpcoming   = "upcoming"    // ещё не открылось
	MyAvailable  = "available"   // можно начинать
	MyInProgress = "in_progress" // идёт попытка
	MyFinished   = "finished"    // попытки использованы или срок прошёл после попытки
	MyExpired    = "expired"     // срок прошёл, а попыток не было
)

func myState(a repo.MyAssignment, now time.Time) string {
	expired := !now.Before(a.EndsAt)
	switch {
	case a.InProgress:
		return MyInProgress
	case a.AttemptsUsed >= a.AttemptsTotal || (expired && a.AttemptsUsed > 0):
		return MyFinished
	case expired:
		return MyExpired
	case a.StartsAt != nil && now.Before(*a.StartsAt):
		return MyUpcoming
	}
	return MyAvailable
}
