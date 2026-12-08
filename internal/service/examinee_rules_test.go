package service

import (
	"errors"
	"testing"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// FR-AS-4: по какой ссылке можно войти.
func TestLinkError(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	ok := repo.LinkTarget{Active: true, EndsAt: later, TimeZone: "Asia/Almaty"}
	cases := []struct {
		name string
		edit func(*repo.LinkTarget)
		want *apierr.Error
	}{
		{"действует", func(*repo.LinkTarget) {}, nil},
		{"открылась", func(x *repo.LinkTarget) { x.StartsAt = &earlier }, nil},
		{"отозвана", func(x *repo.LinkTarget) { x.Revoked = true }, apierr.ErrLinkInvalid},
		{"использована", func(x *repo.LinkTarget) { x.Used = true }, apierr.ErrLinkInvalid},
		{"сотрудник заблокирован", func(x *repo.LinkTarget) { x.Active = false }, apierr.ErrLinkInvalid},
		{"срок наступил", func(x *repo.LinkTarget) { x.EndsAt = now }, apierr.ErrLinkExpired},
		{"ещё не открылась", func(x *repo.LinkTarget) { x.StartsAt = &later }, apierr.ErrLinkNotStarted},
		// Отозванная и просроченная — «не действует»: срок отозванной не продлят.
		{"отозвана и просрочена", func(x *repo.LinkTarget) { x.Revoked, x.EndsAt = true, earlier }, apierr.ErrLinkInvalid},
	}
	for _, c := range cases {
		x := ok
		c.edit(&x)
		err := linkError(x, now)
		var got *apierr.Error
		errors.As(err, &got)
		switch {
		case c.want == nil && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != nil && (got == nil || got.Code != c.want.Code):
			t.Errorf("%s: %v, нужно %s", c.name, err, c.want.Code)
		}
	}
}

// FR-AT-1: доступные, в процессе, завершённые.
func TestMyState(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	cases := []struct {
		name string
		a    repo.MyAssignment
		want string
	}{
		{"можно начинать", repo.MyAssignment{EndsAt: later, AttemptsTotal: 1}, MyAvailable},
		{"не открылось", repo.MyAssignment{StartsAt: &later, EndsAt: later.Add(time.Hour), AttemptsTotal: 1}, MyUpcoming},
		{"идёт", repo.MyAssignment{EndsAt: earlier, AttemptsTotal: 1, AttemptsUsed: 1, InProgress: true}, MyInProgress},
		{"попытки кончились", repo.MyAssignment{EndsAt: later, AttemptsTotal: 2, AttemptsUsed: 2}, MyFinished},
		{"срок прошёл после попытки", repo.MyAssignment{EndsAt: earlier, AttemptsTotal: 2, AttemptsUsed: 1}, MyFinished},
		{"осталась попытка", repo.MyAssignment{EndsAt: later, AttemptsTotal: 2, AttemptsUsed: 1}, MyAvailable},
		{"просрочено", repo.MyAssignment{EndsAt: now, AttemptsTotal: 1}, MyExpired},
	}
	for _, c := range cases {
		if got := myState(c.a, now); got != c.want {
			t.Errorf("%s: %s, нужно %s", c.name, got, c.want)
		}
	}
}
