package service

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Статусы тестирования (FR-T-12).
const (
	TestDraft     = "draft"
	TestPublished = "published"
	TestArchived  = "archived"
)

// transition блокирует тестирование и переводит его в статус, который выбирает next; тот же
// статус — повтор запроса, он ничего не меняет.
func (s *Tests) transition(ctx context.Context, p *auth.Principal, id int64,
	next func(tx pgx.Tx, cur repo.Test) (string, error)) (TestCard, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, err
	}
	if _, err := visibleTest(ctx, s.auth.pool, p, id); err != nil {
		return TestCard{}, err
	}
	now := s.auth.now()
	var out TestCard
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockTest(ctx, tx, id); err != nil {
			return notFound(err)
		}
		cur, err := visibleTest(ctx, tx, p, id)
		if err != nil {
			return err
		}
		status, err := next(tx, cur)
		if err != nil {
			return err
		}
		if status != cur.Status {
			if err := repo.SetTestStatus(ctx, tx, id, status, now); err != nil {
				return err
			}
			if cur, err = repo.GetTest(ctx, tx, id); err != nil {
				return err
			}
		}
		out, err = s.card(ctx, tx, cur)
		return err
	})
	return out, err
}

// activeProject — проект тестирования не в архиве; блокировка не даёт архивировать его до
// конца транзакции.
func activeProject(ctx context.Context, tx pgx.Tx, p *auth.Principal, id int64) (repo.Project, error) {
	if err := repo.LockProject(ctx, tx, id); err != nil {
		return repo.Project{}, notFound(err)
	}
	pr, err := visibleProject(ctx, tx, p, id)
	if err == nil && !pr.IsActive {
		return pr, apierr.ErrProjectArchived
	}
	return pr, err
}

// Publish — тестирование можно назначать (FR-T-12). Правила и достаточность вопросов
// проверяются заново: с сохранения темы могли уйти в архив, а вопросы — отключиться.
func (s *Tests) Publish(ctx context.Context, p *auth.Principal, id int64) (TestCard, error) {
	return s.transition(ctx, p, id, func(tx pgx.Tx, cur repo.Test) (string, error) {
		switch cur.Status {
		case TestArchived:
			return "", apierr.ErrTestArchived
		case TestPublished:
			return TestPublished, nil
		}
		if _, err := activeProject(ctx, tx, p, cur.ProjectID); err != nil {
			return "", err
		}
		rules, err := repo.TestRules(ctx, tx, cur.ID)
		if err != nil {
			return "", err
		}
		ids, err := repo.TestQuestionIDs(ctx, tx, cur.ID)
		if err != nil {
			return "", err
		}
		return TestPublished, s.prepare(ctx, tx, p, cur.ClientID,
			TestInput{TestFields: cur.TestFields, Rules: rules, QuestionIDs: ids})
	})
}

// Unpublish возвращает в черновик тестирование, которое ещё не назначалось (FR-T-14).
func (s *Tests) Unpublish(ctx context.Context, p *auth.Principal, id int64) (TestCard, error) {
	return s.transition(ctx, p, id, func(_ pgx.Tx, cur repo.Test) (string, error) {
		switch {
		case cur.Status == TestArchived:
			return "", apierr.ErrTestArchived
		case cur.FirstAssignedAt != nil:
			return "", apierr.ErrTestAssigned
		}
		return TestDraft, nil
	})
}

// Archive — новых назначений нет, выданные действуют до своего срока (решение 90).
func (s *Tests) Archive(ctx context.Context, p *auth.Principal, id int64) (TestCard, error) {
	return s.transition(ctx, p, id, func(pgx.Tx, repo.Test) (string, error) { return TestArchived, nil })
}

// Restore возвращает из архива (решение 90): назначавшееся — в «опубликовано», оно не менялось;
// остальные — в черновик, публикация проверит вопросы заново.
func (s *Tests) Restore(ctx context.Context, p *auth.Principal, id int64) (TestCard, error) {
	return s.transition(ctx, p, id, func(tx pgx.Tx, cur repo.Test) (string, error) {
		if cur.Status != TestArchived {
			return cur.Status, nil
		}
		if _, err := activeProject(ctx, tx, p, cur.ProjectID); err != nil {
			return "", err
		}
		if cur.FirstAssignedAt != nil {
			return TestPublished, nil
		}
		return TestDraft, nil
	})
}

// Delete удаляет тестирование, которое ни разу не назначалось (решение 90).
func (s *Tests) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if err := s.allow(p); err != nil {
		return err
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockTest(ctx, tx, id); err != nil {
			return notFound(err)
		}
		if _, err := visibleTest(ctx, tx, p, id); err != nil {
			return err
		}
		deleted, err := repo.DeleteTest(ctx, tx, id)
		if err == nil && !deleted {
			return apierr.ErrTestAssigned
		}
		return err
	})
}

// Copy заводит черновик с теми же настройками и правилами в этом или другом проекте (FR-T-13).
// Материал клиента к другому клиенту не переносится (FR-OWN-3). Достаточность вопросов
// проверит сохранение или публикация копии.
func (s *Tests) Copy(ctx context.Context, p *auth.Principal, id, projectID int64) (TestCard, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, err
	}
	var out TestCard
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		src, err := visibleTest(ctx, tx, p, id)
		if err != nil {
			return err
		}
		pr, err := activeProject(ctx, tx, p, projectID)
		if err != nil {
			return err
		}
		rules, err := repo.TestRules(ctx, tx, id)
		if err != nil {
			return err
		}
		ids, err := repo.TestQuestionIDs(ctx, tx, id)
		if err != nil {
			return err
		}
		if pr.ClientID != src.ClientID {
			for _, r := range rules {
				if r.OwnerClientID != nil {
					return apierr.ErrTestClientMaterial
				}
			}
			list, err := repo.ListPool(ctx, tx, src.ClientID, nil, ids)
			if err != nil {
				return err
			}
			for _, q := range list {
				if q.OwnerClientID != nil {
					return apierr.ErrTestClientMaterial
				}
			}
		}
		fields := src.TestFields
		fields.Name = copyName(fields.Name, " (копия)")
		fields.NameKK = copyName(fields.NameKK, " (көшірме)")
		newID, err := repo.CreateTest(ctx, tx, pr.ID, pr.ClientID, fields, p.UserID)
		if err != nil {
			return err
		}
		if err := saveContent(ctx, tx, newID, pr.ClientID, rules, ids); err != nil {
			return err
		}
		t, err := repo.GetTest(ctx, tx, newID)
		if err != nil {
			return err
		}
		out, err = s.card(ctx, tx, t)
		return err
	})
	return out, err
}
