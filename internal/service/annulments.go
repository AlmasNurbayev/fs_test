package service

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Аннулирование результата (4.10.5, FR-AN-1, FR-AN-2).
const (
	AnnulAction   = "annul"
	RestoreAction = "restore"

	maxAnnulReasonLen = 1000
	// maxAnnulBatch — сколько попыток аннулируется одним запросом.
	maxAnnulBatch = 500
)

// Annul аннулирует завершённые попытки с одной причиной (FR-AN-1). Всё или ничего: чужая или
// несуществующая попытка — 422 по attempt_ids, идущая — 409. Уже аннулированные не меняются,
// повтор запроса ничего не дублирует.
func (s *Reports) Annul(ctx context.Context, p *auth.Principal, ids []int64, reason string) error {
	return s.annulment(ctx, p, AnnulAction, ids, reason)
}

// RestoreAttempt снимает аннулирование (FR-AN-2): попытка снова учитывается. Не аннулированная
// не меняется.
func (s *Reports) RestoreAttempt(ctx context.Context, p *auth.Principal, id int64, reason string) error {
	return s.annulment(ctx, p, RestoreAction, []int64{id}, reason)
}

func (s *Reports) annulment(ctx context.Context, p *auth.Principal, action string, ids []int64, reason string) error {
	if !p.Can(auth.PermAttemptsAnnul) {
		return apierr.ErrForbidden
	}
	errs := map[string]string{}
	reason = requiredText(errs, "reason", reason, maxAnnulReasonLen)
	switch {
	case len(ids) == 0:
		errs["attempt_ids"] = "required"
	case len(ids) > maxAnnulBatch:
		errs["attempt_ids"] = "too_many"
	}
	if len(errs) > 0 {
		return apierr.FieldErrors(errs)
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	now := s.auth.now()
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		targets, err := repo.LockAnnulTargets(ctx, tx, ids)
		if err != nil {
			return err
		}
		// Чужую и несуществующую попытку не различаем (IDOR).
		if len(targets) != len(ids) {
			return invalidAttempts(action)
		}
		var change, assignments []int64
		for _, t := range targets {
			if !p.CanSeeClient(t.ClientID) {
				return invalidAttempts(action)
			}
			if action == AnnulAction && t.Status != AttemptFinished {
				return apierr.ErrAttemptNotFinished
			}
			if t.Annulled == (action == RestoreAction) {
				change = append(change, t.ID)
				assignments = append(assignments, t.AssignmentID)
			}
		}
		if len(change) == 0 {
			return nil
		}
		if err := repo.ApplyAnnulment(ctx, tx, repo.Annulment{IDs: change, Action: action, Reason: reason, UserID: p.UserID, Now: now}); err != nil {
			return err
		}
		// Сертификат переходит к следующей сдавшей попытке назначения, если она есть; после
		// отмены — к попытке без сертификата, если действующего нет (решение 130).
		_, err = issueCertificates(ctx, tx, assignments, 0, now)
		return err
	})
}

// invalidAttempts — у одной попытки путь, у пакета — поле.
func invalidAttempts(action string) error {
	if action == RestoreAction {
		return apierr.ErrNotFound
	}
	return apierr.FieldErrors(map[string]string{"attempt_ids": "invalid"})
}
