//go:build integration

package httpapi

import (
	"net/http"
	"slices"
	"testing"
)

// История вопроса (FR-AUD-1): кто и когда создал, менял, отключал вопрос — в audit_log.

func historyOf(t *testing.T, c *client, id int64) []map[string]any {
	t.Helper()
	r := c.do(http.MethodGet, "/questions/"+itoa(id)+"/history", nil)
	expect(t, r, http.StatusOK, "")
	var out []map[string]any
	for _, x := range r.body["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func changedOf(item map[string]any) []string {
	var out []string
	for _, v := range item["changed"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func TestQuestionHistory(t *testing.T) {
	w := newImportWorld(t)
	body := func(text string, weight float64, active bool) map[string]any {
		return map[string]any{"topic_id": w.topic, "type": "single", "text": text, "weight": weight, "is_active": active,
			"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": false}}, "image_ids": []int64{}}
	}
	r := w.adm.do(http.MethodPost, "/questions", body("Первый", 1, true))
	expect(t, r, http.StatusCreated, "")
	id := int64(r.body["id"].(float64))
	path := "/questions/" + itoa(id)

	h := historyOf(t, w.adm, id)
	if len(h) != 1 || h[0]["action"] != "question.create" || h[0]["user_name"] == nil || h[0]["topic_id"] != float64(w.topic) {
		t.Fatalf("после создания: %v", h)
	}

	// Правка записывает только названия изменённых полей, без текстов.
	expect(t, w.adm.do(http.MethodPut, path, body("Первый, исправленный", 2, true)), http.StatusOK, "")
	h = historyOf(t, w.adm, id)
	if len(h) != 2 || h[0]["action"] != "question.update" || !slices.Equal(changedOf(h[0]), []string{"text", "weight"}) {
		t.Fatalf("после правки: %v", h)
	}
	// Сохранение без изменений историю не засоряет.
	expect(t, w.adm.do(http.MethodPut, path, body("Первый, исправленный", 2, true)), http.StatusOK, "")
	if n := len(historyOf(t, w.adm, id)); n != 2 {
		t.Errorf("пустая правка попала в историю: %d записей", n)
	}
	// Отключение — своё действие.
	expect(t, w.adm.do(http.MethodPut, path, body("Первый, исправленный", 2, false)), http.StatusOK, "")
	if h = historyOf(t, w.adm, id); h[0]["action"] != "question.deactivate" {
		t.Errorf("отключение: %v", h[0])
	}

	// Копия помнит, из какого вопроса сделана.
	cp := w.adm.do(http.MethodPost, path+"/clone", nil)
	expect(t, cp, http.StatusCreated, "")
	cpHistory := historyOf(t, w.adm, int64(cp.body["id"].(float64)))
	if len(cpHistory) != 1 || cpHistory[0]["source_question_id"] != float64(id) {
		t.Errorf("история копии: %v", cpHistory)
	}

	// Массовый перенос.
	other := int64(w.adm.do(http.MethodPost, "/topics", map[string]any{"name": "Другая " + w.tag}).body["id"].(float64))
	expect(t, w.adm.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "move", "ids": []int64{id}, "topic_id": other}), http.StatusOK, "")
	if h = historyOf(t, w.adm, id); h[0]["action"] != "question.update" || !slices.Equal(changedOf(h[0]), []string{"topic_id"}) || h[0]["topic_id"] != float64(other) {
		t.Errorf("перенос: %v", h[0])
	}

	// Права: чужого клиента менеджер не видит, тестируемый и аноним тоже.
	mgr := w.e.staff(w.adm, []string{"manager"}, []int64{w.client})
	clientQ := w.adm.do(http.MethodPost, "/questions", map[string]any{"topic_id": w.clientTopic, "type": "single", "text": "Клиентский", "weight": 1, "is_active": true,
		"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": false}}, "image_ids": []int64{}})
	expect(t, clientQ, http.StatusCreated, "")
	otherClient := newClient(t, w.adm, "hc"+w.tag, "Другой "+w.tag)
	foreignTopic := int64(w.adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": otherClient, "name": "Чужая " + w.tag}).body["id"].(float64))
	foreign := w.adm.do(http.MethodPost, "/questions", map[string]any{"topic_id": foreignTopic, "type": "single", "text": "Чужой", "weight": 1, "is_active": true,
		"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": false}}, "image_ids": []int64{}})
	expect(t, foreign, http.StatusCreated, "")
	expect(t, mgr.do(http.MethodGet, "/questions/"+itoa(int64(foreign.body["id"].(float64)))+"/history", nil), http.StatusNotFound, "not_found")
	expect(t, w.e.client().do(http.MethodGet, path+"/history", nil), http.StatusUnauthorized, "")

	// Удаление вопроса, который ещё не использовался.
	expect(t, w.adm.do(http.MethodDelete, path, nil), http.StatusNoContent, "")
	var n int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE entity = 'question' AND entity_id = $1 AND action = 'question.delete'`, id).Scan(&n); err != nil || n != 1 {
		t.Errorf("удаление в журнале: %d, %v", n, err)
	}
}

// Импорт пишет историю по каждому вопросу и помнит номер импорта.
func TestQuestionHistoryFromImport(t *testing.T) {
	w := newImportWorld(t)
	first := w.adm.importUpload(w.form("add", nil), "q.xlsx", xlsxFile(t, importRow("Из импорта", 1, nil), importRow("Второй из импорта", 2, nil)))
	expect(t, first, http.StatusCreated, "")
	imp := int64(first.body["id"].(float64))
	expect(t, commit(w.adm, imp), http.StatusOK, "")
	items := w.questions(w.topic)
	if len(items) != 2 {
		t.Fatalf("вопросов %d", len(items))
	}
	id := int64(items[0].(map[string]any)["id"].(float64))
	h := historyOf(t, w.adm, id)
	if len(h) != 1 || h[0]["action"] != "question.create" || h[0]["import_id"] != float64(imp) {
		t.Fatalf("создание импортом: %v", h)
	}

	// Обновление: с изменением — запись с номером импорта, без изменений — записи нет.
	row := func(text string) []any { return importRow(text, 1, map[string]any{"ID": id}) }
	r := w.adm.importUpload(w.form("update", nil), "q.xlsx", xlsxFile(t, row("Другой текст")))
	expect(t, r, http.StatusCreated, "")
	imp2 := int64(r.body["id"].(float64))
	expect(t, commit(w.adm, imp2), http.StatusOK, "")
	h = historyOf(t, w.adm, id)
	if len(h) != 2 || h[0]["action"] != "question.update" || h[0]["import_id"] != float64(imp2) || !slices.Contains(changedOf(h[0]), "text") {
		t.Fatalf("обновление импортом: %v", h)
	}
	r = w.adm.importUpload(w.form("update", nil), "q.xlsx", xlsxFile(t, row("Другой текст")))
	expect(t, r, http.StatusCreated, "")
	if a := rowAction(r, 2); a != "unchanged" {
		t.Errorf("строка без изменений: %s", a)
	}
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusUnprocessableEntity, "import_empty")
	if n := len(historyOf(t, w.adm, id)); n != 2 {
		t.Errorf("повторная загрузка без изменений добавила записи: %d", n)
	}
}
