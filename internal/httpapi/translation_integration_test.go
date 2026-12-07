//go:build integration

// Интеграционные тесты языков вопроса (FR-LANG-1…4, FR-Q-5, решение 79).
package httpapi

import (
	"context"
	"maps"
	"net/http"
	"testing"
)

func TestQuestionTranslation(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	id := func(r resp, status int) int64 {
		t.Helper()
		expect(t, r, status, "")
		return int64(r.body["id"].(float64))
	}
	topic := id(adm.do(http.MethodPost, "/topics", map[string]any{"name": "Перевод " + tag}), http.StatusCreated)

	option := func(text, kk string, correct bool) map[string]any {
		o := map[string]any{"text": text, "is_correct": correct}
		if kk != "" {
			o["text_kk"] = kk
		}
		return o
	}
	plain := map[string]any{
		"topic_id": topic, "type": "single", "text": "Чем оформляется отпуск? " + tag, "explanation": "Приказом",
		"is_active": true, "image_ids": []int64{},
		"options": []map[string]any{option("Приказ", "", true), option("Письмо", "", false)},
	}
	with := func(base, change map[string]any) map[string]any {
		b := maps.Clone(base)
		maps.Copy(b, change)
		return b
	}
	translation := map[string]any{
		"text_kk": "Демалыс немен рәсімделеді? " + tag,
		"options": []map[string]any{option("Приказ", "Бұйрық", true), option("Письмо", "Хат", false)},
	}
	check := func(r resp, textKK, optionKK, explanationKK any) {
		t.Helper()
		o := r.body["options"].([]any)[0].(map[string]any)
		if r.body["text_kk"] != textKK || o["text_kk"] != optionKK || r.body["explanation_kk"] != explanationKK {
			t.Fatalf("перевод: %v", r.body)
		}
	}

	// Вопрос только на казахском (FR-LANG-1).
	kazakh := map[string]any{
		"topic_id": topic, "type": "single", "text_kk": "Еңбек шарты немен ресімделеді? " + tag,
		"is_active": true, "image_ids": []int64{},
		"options": []map[string]any{option("", "Бұйрық", true), option("", "Хат", false)},
	}
	for _, o := range kazakh["options"].([]map[string]any) {
		delete(o, "text")
	}

	// Не полностью заполненный язык не принимается, без обоих языков — тоже (FR-LANG-2).
	for _, bad := range []map[string]any{
		{"text_kk": "Сұрақ"},
		{"options": translation["options"]},
		{"text": nil},
		{"text": nil, "options": []map[string]any{{"is_correct": true}, {"is_correct": false}}},
	} {
		expect(t, adm.do(http.MethodPost, "/questions", with(plain, bad)), http.StatusUnprocessableEntity, "validation_failed")
	}

	r := adm.do(http.MethodPost, "/questions", with(plain, translation))
	translated := id(r, http.StatusCreated)
	check(r, translation["text_kk"], "Бұйрық", nil)
	r = adm.do(http.MethodPost, "/questions", plain)
	bare := id(r, http.StatusCreated)
	check(r, nil, nil, nil)

	// Казахское пояснение не зависит от перевода вопроса.
	r = adm.do(http.MethodPost, "/questions", with(plain, map[string]any{"explanation_kk": "Бұйрықпен", "text": "Пояснение " + tag}))
	explainedID := id(r, http.StatusCreated)
	check(r, nil, nil, "Бұйрықпен")
	expect(t, adm.do(http.MethodDelete, "/questions/"+itoa(explainedID), nil), http.StatusNoContent, "")
	r = adm.do(http.MethodPost, "/questions", kazakh)
	onlyKK := id(r, http.StatusCreated)
	check(r, kazakh["text_kk"], "Бұйрық", nil)
	if r.body["text"] != nil || r.body["options"].([]any)[0].(map[string]any)["text"] != nil {
		t.Fatalf("вопрос на казахском: %v", r.body)
	}

	// Фильтр по языкам и поиск по казахскому тексту (FR-Q-5, FR-LANG-3).
	only := func(query string, want int64) {
		t.Helper()
		r := adm.do(http.MethodGet, "/questions?topic_id="+itoa(topic)+"&"+query, nil)
		expect(t, r, http.StatusOK, "")
		items := r.body["items"].([]any)
		if len(items) != 1 || int64(items[0].(map[string]any)["id"].(float64)) != want {
			t.Fatalf("%s: %v", query, r.body)
		}
	}
	only("languages=both", translated)
	only("languages=ru", bare)
	only("languages=kk", onlyKK)
	only("q=%D0%B4%D0%B5%D0%BC%D0%B0%D0%BB%D1%8B%D1%81", translated) // «демалыс»
	only("q=%D0%B5%D2%A3%D0%B1%D0%B5%D0%BA", onlyKK)                 // «еңбек»

	// Копия сохраняет перевод; у неиспользованного вопроса его можно убрать.
	r = adm.do(http.MethodPost, "/questions/"+itoa(translated)+"/clone", nil)
	clone := id(r, http.StatusCreated)
	check(r, translation["text_kk"], "Бұйрық", nil)
	r = adm.do(http.MethodPut, "/questions/"+itoa(clone), plain)
	expect(t, r, http.StatusOK, "")
	check(r, nil, nil, nil)

	// Использованный вопрос: перевод добавляется один раз (FR-LANG-4).
	path := "/questions/" + itoa(bare)
	if _, err := e.pool.Exec(context.Background(), `UPDATE questions SET first_used_at = now() WHERE id = $1`, bare); err != nil {
		t.Fatal(err)
	}
	// Вместе с переводом нельзя поменять русский текст, и неполный перевод не принимается.
	expect(t, adm.do(http.MethodPut, path, with(with(plain, translation), map[string]any{"text": "Другое"})),
		http.StatusConflict, "question_used")
	expect(t, adm.do(http.MethodPut, path, with(plain, map[string]any{"text_kk": "Сұрақ"})),
		http.StatusUnprocessableEntity, "validation_failed")
	r = adm.do(http.MethodPut, path, with(plain, translation))
	expect(t, r, http.StatusOK, "")
	check(r, translation["text_kk"], "Бұйрық", nil)
	// Заполненный перевод не меняется и не убирается.
	for _, change := range []map[string]any{
		with(translation, map[string]any{"text_kk": "Басқа"}),
		with(translation, map[string]any{"options": []map[string]any{option("Приказ", "Басқа", true), option("Письмо", "Хат", false)}}),
		{},
	} {
		expect(t, adm.do(http.MethodPut, path, with(plain, change)), http.StatusConflict, "question_used")
	}
	// Пояснение на недостающем языке дописывается как перевод, заполненное — не меняется.
	full := with(with(plain, translation), map[string]any{"explanation_kk": "Бұйрықпен"})
	r = adm.do(http.MethodPut, path, full)
	expect(t, r, http.StatusOK, "")
	check(r, translation["text_kk"], "Бұйрық", "Бұйрықпен")
	expect(t, adm.do(http.MethodPut, path, with(full, map[string]any{"explanation_kk": "Басқа"})), http.StatusConflict, "question_used")
	expect(t, adm.do(http.MethodPut, path, with(plain, translation)), http.StatusConflict, "question_used")
	// Разрешённое у использованного вопроса по-прежнему меняется.
	expect(t, adm.do(http.MethodPut, path, with(full, map[string]any{"is_active": false})), http.StatusOK, "")

	// Использованному казахскому вопросу добавляется русский; новое пояснение — нельзя.
	path = "/questions/" + itoa(onlyKK)
	if _, err := e.pool.Exec(context.Background(), `UPDATE questions SET first_used_at = now() WHERE id = $1`, onlyKK); err != nil {
		t.Fatal(err)
	}
	russian := with(kazakh, map[string]any{
		"text":    "Чем оформляется трудовой договор? " + tag,
		"options": []map[string]any{option("Приказ", "Бұйрық", true), option("Письмо", "Хат", false)},
	})
	expect(t, adm.do(http.MethodPut, path, with(russian, map[string]any{"explanation": "Приказом"})), http.StatusConflict, "question_used")
	r = adm.do(http.MethodPut, path, russian)
	expect(t, r, http.StatusOK, "")
	if r.body["text"] != russian["text"] || r.body["options"].([]any)[0].(map[string]any)["text"] != "Приказ" {
		t.Fatalf("русский язык не добавился: %v", r.body)
	}
	expect(t, adm.do(http.MethodPut, path, kazakh), http.StatusConflict, "question_used")
}
