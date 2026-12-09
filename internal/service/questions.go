package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Questions — банк вопросов (FR-Q-1…4, FR-Q-7, FR-Q-11). Только questions.manage: администратор
// и менеджер (решение 85). Менеджер, ограниченный списком клиентов, видит библиотеку и своих
// клиентов; чужой материал для него не существует (FR-ROLE-2).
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
	all, ids := p.ClientScope()
	f.Scoped, f.ScopeClients = !all, ids
	return repo.ListQuestions(ctx, s.auth.pool, f)
}

// Get — вопрос с вариантами.
func (s *Questions) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	return visibleQuestion(ctx, s.auth.pool, p, id)
}

// visibleQuestion — вопрос, если его владелец в области видимости; чужой — «не найден» (IDOR).
func visibleQuestion(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Question, error) {
	question, err := repo.GetQuestion(ctx, q, id)
	if err != nil {
		return question, notFound(err)
	}
	if !canSeeOwner(p, question.OwnerClientID) {
		return repo.Question{}, apierr.ErrNotFound
	}
	return question, nil
}

// targetTopic — тема, в которую кладут вопрос: существует, видна пользователю и не в архивной
// ветке (FR-ARC-2).
func targetTopic(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Topic, error) {
	t, err := repo.GetTopic(ctx, q, id)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && !canSeeOwner(p, t.OwnerClientID)) {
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

// checkImages — картинки вопроса существуют и принадлежат его владельцу (FR-OWN-5).
// Заодно блокирует их от удаления до конца транзакции.
func checkImages(ctx context.Context, q db.DBTX, p *auth.Principal, ids []int64, owner *int64) error {
	if len(ids) == 0 {
		return nil
	}
	found, err := repo.ShareImages(ctx, q, ids)
	if err != nil {
		return err
	}
	if len(found) != len(ids) {
		return apierr.FieldErrors(map[string]string{"image_ids": "invalid"})
	}
	for _, img := range found {
		if !canSeeOwner(p, img.OwnerClientID) {
			return apierr.FieldErrors(map[string]string{"image_ids": "invalid"})
		}
		if ownerKey(img.OwnerClientID) != ownerKey(owner) {
			return apierr.FieldErrors(map[string]string{"image_ids": "foreign_image"})
		}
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
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) (err error) {
		if out, err = createQuestionTx(ctx, tx, p, in); err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, questionCreated(p.UserID, out, nil, nil))
	})
	return out, err
}

// createQuestionTx заводит вопрос внутри транзакции вызывающего: им же пользуется импорт,
// который сохраняет все строки одной транзакцией (FR-IMP-6).
func createQuestionTx(ctx context.Context, tx pgx.Tx, p *auth.Principal, in QuestionInput) (repo.Question, error) {
	t, err := repo.GetTopic(ctx, tx, in.TopicID)
	if err == nil && t.OwnerClientID != nil && canSeeOwner(p, t.OwnerClientID) {
		if err := lockActiveClient(ctx, tx, *t.OwnerClientID); err != nil {
			return repo.Question{}, err
		}
	}
	if t, err = targetTopic(ctx, tx, p, in.TopicID); err != nil {
		return repo.Question{}, err
	}
	if err := checkVersions(ctx, tx, in.QuestionContent, nil); err != nil {
		return repo.Question{}, err
	}
	if err := checkImages(ctx, tx, p, in.ImageIDs, t.OwnerClientID); err != nil {
		return repo.Question{}, err
	}
	id, err := repo.CreateQuestion(ctx, tx, t.ID, t.OwnerClientID, in.QuestionContent, in.IsActive, p.UserID)
	if err != nil {
		return repo.Question{}, err
	}
	if err := repo.ReplaceOptions(ctx, tx, id, in.Options); err != nil {
		return repo.Question{}, err
	}
	if err := repo.ReplaceQuestionImages(ctx, tx, id, t.OwnerClientID, in.ImageIDs); err != nil {
		return repo.Question{}, err
	}
	return repo.GetQuestion(ctx, tx, id)
}

// Update меняет вопрос. У использованного — только тему того же владельца, «версию по» и
// активность (FR-Q-7, FR-Q-11) и добавляет отсутствовавший язык (FR-LANG-4), любое другое
// изменение — question_used.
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
		q, changed, err := updateQuestionTx(ctx, tx, p, id, in, now)
		if err != nil {
			return err
		}
		out = q
		if e := questionUpdated(p.UserID, id, changed, nil); e != nil {
			return repo.WriteAudit(ctx, tx, *e)
		}
		return nil
	})
	return out, err
}

// updateQuestionTx меняет вопрос внутри транзакции вызывающего (см. createQuestionTx) и
// возвращает названия изменённых полей для истории вопроса.
func updateQuestionTx(ctx context.Context, tx pgx.Tx, p *auth.Principal, id int64, in QuestionInput, now time.Time) (repo.Question, []string, error) {
	// Блокировка раньше чтения: старт попытки с этим вопросом либо уже зафиксирован и виден
	// ниже, либо начнётся после правки и увидит новые варианты (FR-Q-7).
	if err := repo.LockQuestion(ctx, tx, id); err != nil {
		return repo.Question{}, nil, notFound(err)
	}
	cur, err := visibleQuestion(ctx, tx, p, id)
	if err != nil {
		return repo.Question{}, nil, err
	}
	used, err := repo.QuestionUsed(ctx, tx, id)
	if err != nil {
		return repo.Question{}, nil, err
	}
	if !cur.IsActive && in.IsActive && cur.OwnerClientID != nil {
		if err := lockActiveClient(ctx, tx, *cur.OwnerClientID); err != nil {
			return repo.Question{}, nil, err
		}
	}
	if in.TopicID != cur.TopicID {
		t, err := targetTopic(ctx, tx, p, in.TopicID)
		if err != nil {
			return repo.Question{}, nil, err
		}
		// Материал клиента не переносится ни в библиотеку, ни к другому клиенту (FR-OWN-3).
		if ownerKey(t.OwnerClientID) != ownerKey(cur.OwnerClientID) {
			return repo.Question{}, nil, apierr.FieldErrors(map[string]string{"topic_id": "foreign_owner"})
		}
	}
	if err := checkVersions(ctx, tx, in.QuestionContent, &cur.QuestionContent); err != nil {
		return repo.Question{}, nil, err
	}
	updated := false
	if !used {
		if updated, err = repo.UpdateUnusedQuestion(ctx, tx, id, in.TopicID, in.QuestionContent, in.IsActive, now); err != nil {
			return repo.Question{}, nil, err
		}
		if updated {
			if err := repo.ReplaceOptions(ctx, tx, id, in.Options); err != nil {
				return repo.Question{}, nil, err
			}
			if err := replaceImages(ctx, tx, p, cur, in.ImageIDs); err != nil {
				return repo.Question{}, nil, err
			}
		}
	}
	if !updated { // использован
		if !keepsContent(cur.QuestionContent, in.QuestionContent) {
			return repo.Question{}, nil, apierr.ErrQuestionUsed
		}
		if err := addLanguages(ctx, tx, cur, in.QuestionContent); err != nil {
			return repo.Question{}, nil, err
		}
		if err := repo.UpdateUsedQuestion(ctx, tx, id, in.TopicID, in.VersionToID, in.IsActive, now); err != nil {
			return repo.Question{}, nil, notFound(err)
		}
	}
	if cur.IsActive != in.IsActive {
		if err := auditQuestion(ctx, tx, p, id, in.IsActive); err != nil {
			return repo.Question{}, nil, err
		}
	}
	out, err := repo.GetQuestion(ctx, tx, id)
	return out, changedFields(cur, in.TopicID, in.QuestionContent), err
}

// auditQuestion пишет в журнал включение или отключение выдачи вопроса (FR-Q-10).
func auditQuestion(ctx context.Context, q db.DBTX, p *auth.Principal, id int64, active bool) error {
	action := "question.deactivate"
	if active {
		action = "question.activate"
	}
	return repo.WriteAudit(ctx, q, repo.AuditEntry{UserID: p.UserID, Action: action, Entity: "question", EntityID: id})
}

// addLanguages дописывает использованному вопросу то из языков и пояснений, чего у него не
// было (FR-LANG-4). Если это успели добавить параллельно, отвечает question_used.
func addLanguages(ctx context.Context, q db.DBTX, cur repo.Question, next repo.QuestionContent) error {
	for _, l := range []struct {
		lang                   repo.Lang
		text, newText          *string
		explanation, newExplan *string
		option                 func(repo.Option) *string
	}{
		{repo.LangRU, cur.Text, next.Text, cur.Explanation, next.Explanation, func(o repo.Option) *string { return o.Text }},
		{repo.LangKK, cur.TextKK, next.TextKK, cur.ExplanationKK, next.ExplanationKK, func(o repo.Option) *string { return o.TextKK }},
	} {
		if l.text == nil && l.newText != nil {
			options := make([]*string, len(next.Options))
			for i, o := range next.Options {
				options[i] = l.option(o)
			}
			added, err := repo.AddLanguage(ctx, q, cur.ID, l.lang, *l.newText, options)
			if err != nil || !added {
				return cmp.Or(err, error(apierr.ErrQuestionUsed))
			}
		}
		if l.explanation == nil && l.newExplan != nil {
			added, err := repo.AddExplanation(ctx, q, cur.ID, l.lang, *l.newExplan)
			if err != nil || !added {
				return cmp.Or(err, error(apierr.ErrQuestionUsed))
			}
		}
	}
	return nil
}

// replaceImages меняет картинки неиспользованного вопроса и удаляет снятые, если они больше
// нигде не нужны.
func replaceImages(ctx context.Context, q db.DBTX, p *auth.Principal, cur repo.Question, ids []int64) error {
	if slices.Equal(cur.ImageIDs, ids) {
		return nil
	}
	if err := checkImages(ctx, q, p, ids, cur.OwnerClientID); err != nil {
		return err
	}
	if err := repo.ReplaceQuestionImages(ctx, q, cur.ID, cur.OwnerClientID, ids); err != nil {
		return err
	}
	return repo.DeleteOrphanImages(ctx, q, cur.ImageIDs)
}

// Clone — копия вопроса в той же теме, а значит у того же владельца (FR-Q-7, FR-OWN-3).
func (s *Questions) Clone(ctx context.Context, p *auth.Principal, id int64) (repo.Question, error) {
	if err := s.allow(p); err != nil {
		return repo.Question{}, err
	}
	var out repo.Question
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		src, err := visibleQuestion(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if src.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *src.OwnerClientID); err != nil {
				return err
			}
		}
		if _, err := targetTopic(ctx, tx, p, src.TopicID); err != nil {
			return err
		}
		newID, err := repo.CloneQuestion(ctx, tx, id, p.UserID)
		if err != nil {
			return notFound(err)
		}
		if out, err = repo.GetQuestion(ctx, tx, newID); err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, questionCreated(p.UserID, out, nil, &id))
	})
	return out, err
}

// Delete удаляет вопрос, который ещё не попадал в попытки (FR-Q-5, FR-Q-7).
func (s *Questions) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if err := s.allow(p); err != nil {
		return err
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		// Блокировка до проверки: идущий старт попытки с вопросом сначала зафиксируется, и
		// DELETE его увидит (FR-Q-7, DB_SCHEMA.md, разд. 3.4).
		if err := repo.LockQuestion(ctx, tx, id); err != nil {
			return notFound(err)
		}
		cur, err := visibleQuestion(ctx, tx, p, id)
		if err != nil {
			return err
		}
		n, err := repo.DeleteUnusedQuestions(ctx, tx, []int64{id})
		if err == nil && n != 1 {
			return apierr.ErrQuestionUsed // транзакция откатит и удаление отключений
		}
		if err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{UserID: p.UserID, Action: actionQuestionDelete, Entity: "question", EntityID: id,
			Diff: map[string]any{"topic_id": cur.TopicID}})
	})
}

// Массовые действия над вопросами (FR-Q-5).
const (
	BulkMove       = "move"
	BulkDeactivate = "deactivate"
	BulkDelete     = "delete"
	// MaxBulk — сколько вопросов берётся за раз: наибольшая страница списка.
	MaxBulk = 200
)

// BulkInput — массовое действие; TopicID — только для переноса.
type BulkInput struct {
	Action  string
	IDs     []int64
	TopicID int64
}

// Bulk выполняет действие над всеми выбранными вопросами или ни над одним: если хотя бы один
// не подходит, возвращает bulk_rejected с причиной по каждому такому. Включения здесь нет —
// вопросы включают по одному (раздел 4.13 требований). Возвращает число изменённых.
func (s *Questions) Bulk(ctx context.Context, p *auth.Principal, in BulkInput) (int, error) {
	if err := s.allow(p); err != nil {
		return 0, err
	}
	slices.Sort(in.IDs)
	in.IDs = slices.Compact(in.IDs)
	errs := map[string]string{}
	if len(in.IDs) == 0 || len(in.IDs) > MaxBulk {
		errs["ids"] = "invalid"
	}
	switch in.Action {
	case BulkMove:
		if in.TopicID < 1 {
			errs["topic_id"] = "required"
		}
	case BulkDeactivate, BulkDelete:
	default:
		errs["action"] = "invalid"
	}
	if len(errs) > 0 {
		return 0, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	changed := 0
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		var target *int64 // ключ владельца темы назначения
		if in.Action == BulkMove {
			t, err := targetTopic(ctx, tx, p, in.TopicID)
			if err != nil {
				return err
			}
			key := ownerKey(t.OwnerClientID)
			target = &key
		}
		found, err := repo.LockQuestions(ctx, tx, in.IDs)
		if err != nil {
			return err
		}
		// Чужие вопросы для пользователя не существуют: в причинах отказа они — not_found.
		found = slices.DeleteFunc(found, func(q repo.QuestionState) bool { return !canSeeOwner(p, q.OwnerClientID) })
		if problems := bulkProblems(in.Action, in.IDs, found, target); len(problems) > 0 {
			return apierr.ErrBulkRejected.WithDetails(map[string]any{"items": problems})
		}
		switch in.Action {
		case BulkMove:
			if changed, err = repo.MoveQuestions(ctx, tx, in.IDs, in.TopicID, now); err != nil {
				return err
			}
			entries := make([]repo.AuditEntry, 0, len(in.IDs))
			for _, id := range in.IDs {
				e := questionUpdated(p.UserID, id, []string{"topic_id"}, nil)
				e.Diff["topic_id"] = in.TopicID
				entries = append(entries, *e)
			}
			return repo.WriteAuditBatch(ctx, tx, entries)
		case BulkDeactivate:
			var off []int64
			if off, err = repo.DeactivateQuestions(ctx, tx, in.IDs, now); err != nil {
				return err
			}
			for _, id := range off {
				if err := auditQuestion(ctx, tx, p, id, false); err != nil {
					return err
				}
			}
			changed = len(off)
		case BulkDelete:
			if changed, err = repo.DeleteUnusedQuestions(ctx, tx, in.IDs); err == nil && changed != len(in.IDs) {
				// Строки заблокированы и проверены выше, так что сюда не попасть; если всё же
				// попали, откатываем вместе с отключениями и ссылками копий (FR-Q-7).
				return fmt.Errorf("массовое удаление: удалено %d вопросов из %d", changed, len(in.IDs))
			}
			entries := make([]repo.AuditEntry, 0, len(in.IDs))
			for _, id := range in.IDs {
				entries = append(entries, repo.AuditEntry{UserID: p.UserID, Action: actionQuestionDelete, Entity: "question", EntityID: id})
			}
			return repo.WriteAuditBatch(ctx, tx, entries)
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}
