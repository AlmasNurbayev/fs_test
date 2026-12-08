package httpapi

import (
	"net/http"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

// Отключение вопросов для клиента и предупреждение о нехватке (FR-Q-10).

type clientQuestionDTO struct {
	Question questionSummaryDTO `json:"question"`
	Excluded bool               `json:"excluded"`
}

type shortTestDTO struct {
	ID          int64    `json:"id"`
	Name        *string  `json:"name"`
	NameKK      *string  `json:"name_kk"`
	ClientName  string   `json:"client_name"`
	ProjectName string   `json:"project_name"`
	Languages   []string `json:"languages"`
}

// forClient — GET /clients/{clientId}/questions: вопросы, которые могут попасть в тестирования
// клиента, с признаком «отключён для него»; фильтры — как у банка и excluded.
func (h *questionHandlers) forClient(w http.ResponseWriter, r *http.Request) {
	clientID, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := questionFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if f.Excluded, err = queryBool(r, "excluded"); err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.ForClient(r.Context(), PrincipalFrom(r.Context()), clientID, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]clientQuestionDTO, 0, len(list))
	for _, q := range list {
		items = append(items, clientQuestionDTO{Question: toQuestionSummary(q.Question), Excluded: q.Excluded})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// exclude — PUT и DELETE /clients/{clientId}/questions/{questionId}/exclusion.
func (h *questionHandlers) exclude(excluded bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clientID, err := pathID(r, "clientId")
		if err != nil {
			WriteError(w, r, err)
			return
		}
		questionID, err := pathID(r, "questionId")
		if err != nil {
			WriteError(w, r, err)
			return
		}
		if err := h.svc.Exclude(r.Context(), PrincipalFrom(r.Context()), clientID, questionID, excluded); err != nil {
			WriteError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// disableImpact — POST /questions/disable-impact: каким опубликованным тестированиям перестанет
// хватать вопросов, если отключить эти (для всех или для клиента). Ничего не меняет.
func (h *questionHandlers) disableImpact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QuestionIDs []int64 `json:"question_ids"`
		ClientID    *int64  `json:"client_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.ClientID != nil && *req.ClientID < 1 {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"client_id": "invalid"}))
		return
	}
	impact, err := h.svc.Impact(r.Context(), PrincipalFrom(r.Context()), req.QuestionIDs, req.ClientID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	tests := make([]shortTestDTO, 0, len(impact.Tests))
	for _, s := range impact.Tests {
		tests = append(tests, shortTestDTO{
			ID: s.Test.ID, Name: s.Test.Name, NameKK: s.Test.NameKK,
			ClientName: s.Test.ClientName, ProjectName: s.Test.ProjectName, Languages: s.Languages,
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"tests": tests, "other_tests": impact.Hidden})
}
