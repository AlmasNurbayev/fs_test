package service

import (
	"context"
	"slices"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// История вопроса: кто и когда создал, изменил, отключил или удалил его — в audit_log
// (FR-AUD-1). Тексты в журнал не пишутся, только названия изменённых полей.
const (
	actionQuestionCreate = "question.create"
	actionQuestionUpdate = "question.update"
	actionQuestionDelete = "question.delete"
)

// ptrEqual сравнивает значения, на которые указывают, а не сами указатели.
func ptrEqual[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// changedFields называет поля, которые правка меняет у вопроса cur (пустой список — правка
// ничего не изменила). Включение и отключение пишутся отдельным действием (FR-Q-10).
func changedFields(cur repo.Question, topicID int64, next repo.QuestionContent) []string {
	var out []string
	add := func(changed bool, name string) {
		if changed {
			out = append(out, name)
		}
	}
	add(topicID != cur.TopicID, "topic_id")
	add(next.Type != cur.Type, "type")
	add(!ptrEqual(next.Text, cur.Text), "text")
	add(!ptrEqual(next.TextKK, cur.TextKK), "text_kk")
	add(next.Weight != cur.Weight, "weight")
	add(!ptrEqual(next.Difficulty, cur.Difficulty), "difficulty")
	add(!ptrEqual(next.Explanation, cur.Explanation), "explanation")
	add(!ptrEqual(next.ExplanationKK, cur.ExplanationKK), "explanation_kk")
	add(!ptrEqual(next.SoftwareID, cur.SoftwareID), "software_id")
	add(!ptrEqual(next.VersionFromID, cur.VersionFromID), "version_from_id")
	add(!ptrEqual(next.VersionToID, cur.VersionToID), "version_to_id")
	add(!slices.EqualFunc(next.Options, cur.Options, func(a, b repo.Option) bool {
		return a.IsCorrect == b.IsCorrect && ptrEqual(a.Text, b.Text) && ptrEqual(a.TextKK, b.TextKK)
	}), "options")
	add(!slices.Equal(next.ImageIDs, cur.ImageIDs), "images")
	return out
}

// questionCreated — запись о новом вопросе; importID и sourceID заполняются, если вопрос создан
// импортом или копированием.
func questionCreated(userID int64, q repo.Question, importID, sourceID *int64) repo.AuditEntry {
	diff := map[string]any{"topic_id": q.TopicID}
	if importID != nil {
		diff["import_id"] = *importID
	}
	if sourceID != nil {
		diff["source_question_id"] = *sourceID
	}
	return repo.AuditEntry{UserID: userID, Action: actionQuestionCreate, Entity: "question", EntityID: q.ID, Diff: diff}
}

// questionUpdated — запись об изменении; nil, если менять было нечего.
func questionUpdated(userID, id int64, changed []string, importID *int64) *repo.AuditEntry {
	if len(changed) == 0 {
		return nil
	}
	diff := map[string]any{"changed": changed}
	if importID != nil {
		diff["import_id"] = *importID
	}
	return &repo.AuditEntry{UserID: userID, Action: actionQuestionUpdate, Entity: "question", EntityID: id, Diff: diff}
}

// HistoryItem — одна запись истории вопроса.
type HistoryItem struct {
	ID               int64
	At               time.Time
	UserID           *int64
	UserName         *string
	Action           string
	Changed          []string
	TopicID          *int64
	ImportID         *int64
	SourceQuestionID *int64
}

// MaxHistory — сколько последних записей отдаёт история вопроса.
const MaxHistory = 200

// History — кто и когда создавал, менял, включал и отключал вопрос; новые сверху. Вопрос
// должен быть виден пользователю, как и в карточке.
func (s *Questions) History(ctx context.Context, p *auth.Principal, id int64) ([]HistoryItem, error) {
	if err := s.allow(p); err != nil {
		return nil, err
	}
	if _, err := visibleQuestion(ctx, s.auth.pool, p, id); err != nil {
		return nil, err
	}
	rows, err := repo.ListAudit(ctx, s.auth.pool, "question", id, MaxHistory)
	if err != nil {
		return nil, err
	}
	out := make([]HistoryItem, 0, len(rows))
	for _, r := range rows {
		item := HistoryItem{ID: r.ID, At: r.At, UserID: r.UserID, UserName: r.UserName, Action: r.Action, Changed: []string{},
			TopicID: diffID(r.Diff, "topic_id"), ImportID: diffID(r.Diff, "import_id"), SourceQuestionID: diffID(r.Diff, "source_question_id")}
		if list, ok := r.Diff["changed"].([]any); ok {
			for _, v := range list {
				if name, ok := v.(string); ok {
					item.Changed = append(item.Changed, name)
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// diffID читает число из JSON-разбора diff (числа приходят как float64).
func diffID(diff map[string]any, key string) *int64 {
	f, ok := diff[key].(float64)
	if !ok {
		return nil
	}
	id := int64(f)
	return &id
}
