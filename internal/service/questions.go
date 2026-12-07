package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Questions — банк вопросов (FR-Q-1…4, FR-Q-7, FR-Q-11). Только questions.manage
// (администратор и методист — они видят всех клиентов): менеджеру правильные ответы
// недоступны, его экран отключения вопросов (FR-Q-10) — отдельный.
type Questions struct {
	auth *Auth
}

// NewQuestions создаёт сервис вопросов.
func NewQuestions(a *Auth) *Questions { return &Questions{auth: a} }

// QuestionInput — вопрос из запроса.
type QuestionInput struct {
	TopicID  int64
	IsActive bool
	repo.QuestionContent
}

func (s *Questions) allow(p *auth.Principal) error {
	if !p.Can(auth.PermQuestionsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// List — страница вопросов.
func (s *Questions) List(ctx context.Context, p *auth.Principal, f repo.QuestionFilter) ([]repo.Question, int, error) {
	if err := s.allow(p); err != nil {
		return nil, 0, err
	}
	return repo.ListQuestions(ctx, s.auth.pool, f)
}

// Get — вопрос с вариантами.
func (s *Questions) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	q, err := repo.GetQuestion(ctx, s.auth.pool, id)
	return q, notFound(err)
}

// targetTopic — тема, в которую кладут вопрос: существует и не в архивной ветке (FR-ARC-2).
func targetTopic(ctx context.Context, q db.DBTX, id int64) (repo.Topic, error) {
	t, err := repo.GetTopic(ctx, q, id)
	if errors.Is(err, repo.ErrNotFound) {
		return t, apierr.FieldErrors(map[string]string{"topic_id": "invalid"})
	}
	if err != nil {
		return t, err
	}
	path, err := repo.TopicPath(ctx, q, id)
	if err != nil {
		return t, err
	}
	if !branchActive(path) {
		return t, apierr.ErrTopicArchived
	}
	return t, nil
}

// checkVersions — ПО и диапазон версий (FR-Q-11): версии принадлежат ПО вопроса, «по» не
// раньше «с»; архивные ПО и версии нельзя выбрать заново (FR-ARC-2), но уже выбранные
// остаются. cur — прежнее содержимое, nil — новый вопрос.
func checkVersions(ctx context.Context, q db.DBTX, c repo.QuestionContent, cur *repo.QuestionContent) error {
	fail := func(field, code string) error { return apierr.FieldErrors(map[string]string{field: code}) }
	if c.SoftwareID == nil {
		if c.VersionFromID != nil || c.VersionToID != nil {
			return fail("software_id", "required")
		}
		return nil
	}
	if c.VersionFromID == nil {
		return fail("version_from_id", "required")
	}
	if cur == nil {
		cur = &repo.QuestionContent{}
	}
	sw, err := repo.GetSoftware(ctx, q, *c.SoftwareID)
	if errors.Is(err, repo.ErrNotFound) {
		return fail("software_id", "invalid")
	}
	if err != nil {
		return err
	}
	if !sw.IsActive && !samePtr(cur.SoftwareID, c.SoftwareID) {
		return fail("software_id", "archived")
	}
	version := func(field string, id, was *int64) (repo.SoftwareVersion, error) {
		v, err := repo.GetVersion(ctx, q, *id)
		if errors.Is(err, repo.ErrNotFound) || (err == nil && v.SoftwareID != *c.SoftwareID) {
			return v, fail(field, "invalid")
		}
		if err == nil && !v.IsActive && !samePtr(was, id) {
			return v, fail(field, "archived")
		}
		return v, err
	}
	from, err := version("version_from_id", c.VersionFromID, cur.VersionFromID)
	if err != nil || c.VersionToID == nil {
		return err
	}
	to, err := version("version_to_id", c.VersionToID, cur.VersionToID)
	if err != nil {
		return err
	}
	if versionNumber(to) < versionNumber(from) {
		return fail("version_to_id", "before_from")
	}
	return nil
}

// Create заводит вопрос в теме; владелец вопроса — владелец темы (FR-OWN-1). У клиента в
// архиве и в архивной ветке тем вопросы не заводят (FR-ARC-1, FR-ARC-2).
func (s *Questions) Create(ctx context.Context, p *auth.Principal, in QuestionInput) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	if errs := normalizeQuestion(&in.QuestionContent); len(errs) > 0 {
		return repo.Question{}, apierr.FieldErrors(errs)
	}
	var out repo.Question
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		t, err := repo.GetTopic(ctx, tx, in.TopicID)
		if err == nil && t.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *t.OwnerClientID); err != nil {
				return err
			}
		}
		if t, err = targetTopic(ctx, tx, in.TopicID); err != nil {
			return err
		}
		if err := checkVersions(ctx, tx, in.QuestionContent, nil); err != nil {
			return err
		}
		id, err := repo.CreateQuestion(ctx, tx, t.ID, t.OwnerClientID, in.QuestionContent, in.IsActive, p.UserID)
		if err != nil {
			return err
		}
		if err := repo.ReplaceOptions(ctx, tx, id, in.Options); err != nil {
			return err
		}
		out, err = repo.GetQuestion(ctx, tx, id)
		return err
	})
	return out, err
}

// Update меняет вопрос. У использованного — только тему того же владельца, «версию по» и
// активность (FR-Q-7, FR-Q-11), любое другое изменение — question_used.
func (s *Questions) Update(ctx context.Context, p *auth.Principal, id int64, in QuestionInput) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	if errs := normalizeQuestion(&in.QuestionContent); len(errs) > 0 {
		return repo.Question{}, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	var out repo.Question
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		cur, err := repo.GetQuestion(ctx, tx, id)
		if err != nil {
			return notFound(err)
		}
		if !cur.IsActive && in.IsActive && cur.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *cur.OwnerClientID); err != nil {
				return err
			}
		}
		if in.TopicID != cur.TopicID {
			t, err := targetTopic(ctx, tx, in.TopicID)
			if err != nil {
				return err
			}
			// Материал клиента не переносится ни в библиотеку, ни к другому клиенту (FR-OWN-3).
			if ownerKey(t.OwnerClientID) != ownerKey(cur.OwnerClientID) {
				return apierr.FieldErrors(map[string]string{"topic_id": "foreign_owner"})
			}
		}
		if err := checkVersions(ctx, tx, in.QuestionContent, &cur.QuestionContent); err != nil {
			return err
		}
		updated := false
		if cur.FirstUsedAt == nil {
			if updated, err = repo.UpdateUnusedQuestion(ctx, tx, id, in.TopicID, in.QuestionContent, in.IsActive, now); err != nil {
				return err
			}
			if updated {
				if err := repo.ReplaceOptions(ctx, tx, id, in.Options); err != nil {
					return err
				}
			}
		}
		if !updated { // использован — в том числе попал в попытку прямо сейчас
			if !sameContent(cur.QuestionContent, in.QuestionContent) {
				return apierr.ErrQuestionUsed
			}
			if err := repo.UpdateUsedQuestion(ctx, tx, id, in.TopicID, in.VersionToID, in.IsActive, now); err != nil {
				return notFound(err)
			}
		}
		out, err = repo.GetQuestion(ctx, tx, id)
		return err
	})
	return out, err
}

// Clone — копия вопроса в той же теме, а значит у того же владельца (FR-Q-7, FR-OWN-3).
func (s *Questions) Clone(ctx context.Context, p *auth.Principal, id int64) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	var out repo.Question
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		src, err := repo.GetQuestion(ctx, tx, id)
		if err != nil {
			return notFound(err)
		}
		if src.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *src.OwnerClientID); err != nil {
				return err
			}
		}
		if _, err := targetTopic(ctx, tx, src.TopicID); err != nil {
			return err
		}
		newID, err := repo.CloneQuestion(ctx, tx, id, p.UserID)
		if err != nil {
			return notFound(err)
		}
		out, err = repo.GetQuestion(ctx, tx, newID)
		return err
	})
	return out, err
}

// Delete удаляет вопрос, который ещё не попадал в попытки (FR-Q-5, FR-Q-7).
func (s *Questions) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if err := s.allow(p); err != nil {
		return err
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if _, err := repo.GetQuestion(ctx, tx, id); err != nil {
			return notFound(err)
		}
		ok, err := repo.DeleteUnusedQuestion(ctx, tx, id)
		if err == nil && !ok {
			return apierr.ErrQuestionUsed // транзакция откатит и удаление отключений
		}
		return err
	})
}
