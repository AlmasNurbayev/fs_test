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

// ClientQuestion — вопрос, который может попасть в тестирования клиента, и отключён ли он
// для этого клиента (FR-Q-10).
type ClientQuestion struct {
	repo.Question
	Excluded bool
}

// ForClient — вопросы библиотеки и клиента, активные для всех: их менеджер может отключить
// для этого клиента.
func (s *Questions) ForClient(ctx context.Context, p *auth.Principal, clientID int64, f repo.QuestionFilter) ([]ClientQuestion, int, error) {
	if err := s.allow(p); err != nil {
		return nil, 0, err
	}
	if !p.CanSeeClient(clientID) {
		return nil, 0, apierr.ErrNotFound
	}
	if _, err := repo.GetClient(ctx, s.auth.pool, clientID); err != nil {
		return nil, 0, notFound(err)
	}
	active := true
	f.ForClient, f.IsActive = clientID, &active
	list, total, err := repo.ListQuestions(ctx, s.auth.pool, f)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int64, len(list))
	for i, q := range list {
		ids[i] = q.ID
	}
	excluded, err := repo.ExcludedAmong(ctx, s.auth.pool, clientID, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ClientQuestion, len(list))
	for i, q := range list {
		out[i] = ClientQuestion{Question: q, Excluded: excluded[q.ID]}
	}
	return out, total, nil
}

// Exclude отключает вопрос для клиента или включает обратно (FR-Q-10); повтор ничего не меняет.
func (s *Questions) Exclude(ctx context.Context, p *auth.Principal, clientID, questionID int64, excluded bool) error {
	if err := s.allow(p); err != nil {
		return err
	}
	if !p.CanSeeClient(clientID) {
		return apierr.ErrNotFound
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if _, err := repo.GetClient(ctx, tx, clientID); err != nil {
			return notFound(err)
		}
		q, err := visibleQuestion(ctx, tx, p, questionID)
		if err != nil {
			return err
		}
		// Чужой материал этому клиенту не выдаётся, отключать нечего (FR-OWN-2).
		if q.OwnerClientID != nil && *q.OwnerClientID != clientID {
			return apierr.ErrNotFound
		}
		changed, err := repo.SetExclusion(ctx, tx, clientID, questionID, p.UserID, excluded)
		if err != nil || !changed {
			return err
		}
		action := "question.include"
		if excluded {
			action = "question.exclude"
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{
			UserID: p.UserID, Action: action, Entity: "question", EntityID: questionID,
			Diff: map[string]any{"client_id": clientID},
		})
	})
}

// ShortTest — опубликованное тестирование, которому перестанет хватать вопросов.
type ShortTest struct {
	Test      repo.Test
	Languages []string
}

// DisableImpact — какие тестирования останутся без вопросов, если отключить эти.
type DisableImpact struct {
	Tests []ShortTest
	// Hidden — столько же тестирований клиентов вне области видимости пользователя.
	Hidden int
}

// Impact считает до отключения, чему перестанет хватать вопросов (FR-Q-10); clientID = nil —
// отключение для всех, иначе — только для клиента. Это предупреждение: отключить можно.
func (s *Questions) Impact(ctx context.Context, p *auth.Principal, ids []int64, clientID *int64) (DisableImpact, error) {
	out := DisableImpact{Tests: []ShortTest{}}
	if err := s.allow(p); err != nil {
		return out, err
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 || len(ids) > MaxBulk {
		return out, apierr.FieldErrors(map[string]string{"question_ids": "invalid"})
	}
	var client int64
	if clientID != nil {
		if client = *clientID; !p.CanSeeClient(client) {
			return out, apierr.ErrNotFound
		}
	}
	for _, id := range ids {
		if _, err := visibleQuestion(ctx, s.auth.pool, p, id); err != nil {
			return out, err
		}
	}
	tests, err := repo.PublishedUsing(ctx, s.auth.pool, ids, client)
	if err != nil {
		return out, err
	}
	for _, t := range tests {
		langs, err := newlyShort(ctx, s.auth.pool, t, ids)
		if err != nil {
			return out, err
		}
		switch {
		case len(langs) == 0:
		case p.CanSeeClient(t.ClientID):
			out.Tests = append(out.Tests, ShortTest{Test: t, Languages: langs})
		default:
			out.Hidden++
		}
	}
	return out, nil
}

// testShortages — чего тестированию не хватает прямо сейчас.
func testShortages(ctx context.Context, q db.DBTX, t repo.Test) ([]Shortage, error) {
	if t.Source == SourceList {
		ids, err := repo.TestQuestionIDs(ctx, q, t.ID)
		if err != nil {
			return nil, err
		}
		list, err := repo.ListPool(ctx, q, t.ClientID, t.SoftwareVersionID, ids)
		if err != nil {
			return nil, err
		}
		return listShortages(t.TestFields, listCounts(list, nil)), nil
	}
	rules, err := repo.TestRules(ctx, q, t.ID)
	if err != nil {
		return nil, err
	}
	paths, err := rulePaths(ctx, q, rules)
	if err != nil {
		return nil, err
	}
	counts, err := repo.CountPool(ctx, q, t.ClientID, t.SoftwareVersionID, rules)
	if err != nil {
		return nil, err
	}
	return shortages(t.TestFields, rules, neededByRule(rules, paths), counts), nil
}

// newlyShort — языки тестирования, на которых вопросов хватает сейчас, но не хватит без ids.
func newlyShort(ctx context.Context, q db.DBTX, t repo.Test, ids []int64) ([]string, error) {
	if t.Source == SourceList {
		inList, err := repo.TestQuestionIDs(ctx, q, t.ID)
		if err != nil {
			return nil, err
		}
		list, err := repo.ListPool(ctx, q, t.ClientID, t.SoftwareVersionID, inList)
		if err != nil {
			return nil, err
		}
		before := listShortages(t.TestFields, listCounts(list, nil))
		return newLanguages(before, listShortages(t.TestFields, listCounts(list, ids))), nil
	}
	rules, err := repo.TestRules(ctx, q, t.ID)
	if err != nil {
		return nil, err
	}
	paths, err := rulePaths(ctx, q, rules)
	if err != nil {
		return nil, err
	}
	needed := neededByRule(rules, paths)
	short := func(without ...int64) ([]Shortage, error) {
		counts, err := repo.CountPool(ctx, q, t.ClientID, t.SoftwareVersionID, rules, without...)
		if err != nil {
			return nil, err
		}
		return shortages(t.TestFields, rules, needed, counts), nil
	}
	before, err := short()
	if err != nil {
		return nil, err
	}
	after, err := short(ids...)
	if err != nil {
		return nil, err
	}
	return newLanguages(before, after), nil
}

// newLanguages — языки, нехватка на которых появилась.
func newLanguages(before, after []Shortage) []string {
	has := func(list []Shortage, lang string) bool {
		return slices.ContainsFunc(list, func(s Shortage) bool { return s.Lang == lang })
	}
	var out []string
	for _, lang := range []string{"ru", "kk"} {
		if has(after, lang) && !has(before, lang) {
			out = append(out, lang)
		}
	}
	return out
}
