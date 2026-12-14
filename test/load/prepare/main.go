// Команда prepare готовит данные нагрузочного теста (scripts/load.sh, NFR-P-1) через API, как
// это делал бы менеджер: первый вход администратора, клиент, проект, банк вопросов импортом
// (основная тема и тема с картинками), сотрудники, тестирование и назначения по ссылкам.
// Пишет JSON с токенами ссылок — по одному на виртуального тестируемого k6.
//
// Использование: go run ./test/load/prepare -api URL -people N -bank N -out data.json
// Логин и пароли первого администратора — LOAD_ADMIN_LOGIN, LOAD_ADMIN_PASSWORD, LOAD_ADMIN_NEW_PASSWORD.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/test/fixtures"
)

const (
	perTest      = 20 // вопросов в попытке: 19 из основной темы и 1 с картинкой
	imageBank    = 10 // вопросов с картинками
	generateStep = 50 // сотрудников за один запрос генерации (у каждого считается хеш пароля)
)

func main() {
	api := flag.String("api", "http://127.0.0.1:18090", "адрес API")
	origin := flag.String("origin", "http://localhost:18090", "PUBLIC_URL API: заголовок Origin (CSRF)")
	people := flag.Int("people", 100, "тестируемых")
	bank := flag.Int("bank", 2000, "вопросов в основной теме")
	out := flag.String("out", "data.json", "файл с токенами ссылок")
	flag.Parse()
	c := &client{api: *api + "/api/v1", origin: *origin}
	if err := run(c, *people, *bank, *out); err != nil {
		fmt.Fprintln(os.Stderr, "prepare:", err)
		os.Exit(1)
	}
}

func run(c *client, people, bank int, out string) error {
	start := time.Now()
	jar, _ := cookiejar.New(nil)
	c.http = &http.Client{Jar: jar, Timeout: 5 * time.Minute}
	login, password, next := os.Getenv("LOAD_ADMIN_LOGIN"), os.Getenv("LOAD_ADMIN_PASSWORD"), os.Getenv("LOAD_ADMIN_NEW_PASSWORD")
	if err := c.json(http.MethodPost, "/auth/login", map[string]string{"login": login, "password": password}, nil); err != nil {
		return err
	}
	if err := c.json(http.MethodPut, "/me/password", map[string]string{"current_password": password, "new_password": next}, nil); err != nil {
		return err
	}

	tag := strconv.FormatInt(time.Now().Unix(), 36)
	var id struct {
		ID int64 `json:"id"`
	}
	if err := c.json(http.MethodPost, "/clients", map[string]any{"code": "load" + tag, "name": "ТОО «Нагрузка " + tag + "»"}, &id); err != nil {
		return err
	}
	clientID := id.ID
	if err := c.json(http.MethodPost, "/projects", map[string]any{"client_id": clientID, "name": "Нагрузка"}, &id); err != nil {
		return err
	}
	projectID := id.ID

	mainTopic, err := c.importTopic("Нагрузка: основная "+tag, mainBook(bank))
	if err != nil {
		return err
	}
	imageTopic, err := c.importTopic("Нагрузка: картинки "+tag, imageBook)
	if err != nil {
		return err
	}

	var examinees []int64
	for done := 0; done < people; done += generateStep {
		batch := make([]map[string]any, 0, generateStep)
		for i := done; i < min(done+generateStep, people); i++ {
			batch = append(batch, map[string]any{"full_name": fmt.Sprintf("Тестируемый %03d %s", i+1, tag)})
		}
		var r struct {
			Items []struct {
				Examinee struct {
					ID int64 `json:"id"`
				} `json:"examinee"`
			} `json:"items"`
		}
		if err := c.json(http.MethodPost, fmt.Sprintf("/clients/%d/examinees/generate", clientID), map[string]any{"people": batch}, &r); err != nil {
			return err
		}
		for _, x := range r.Items {
			examinees = append(examinees, x.Examinee.ID)
		}
	}

	rule := func(topic int64, n int) map[string]any {
		return map[string]any{"topic_id": topic, "include_subtopics": true, "question_count": n}
	}
	if err := c.json(http.MethodPost, "/tests", map[string]any{
		"project_id": projectID, "name": "Нагрузка " + tag, "name_kk": nil, "lang_ru": true, "lang_kk": false,
		"description": nil, "software_version_id": nil, "time_limit_sec": 3600, "pass_mode": "percent",
		"pass_score": 70, "max_attempts": 1, "shuffle_questions": true, "shuffle_options": true,
		"result_visibility": "summary", "issue_certificate": false,
		"rules": []any{rule(mainTopic, perTest-1), rule(imageTopic, 1)},
	}, &id); err != nil {
		return err
	}
	testID := id.ID
	if err := c.json(http.MethodPost, fmt.Sprintf("/tests/%d/publish", testID), nil, nil); err != nil {
		return err
	}

	var assigned struct {
		Created []struct {
			Link struct {
				URL string `json:"url"`
			} `json:"link"`
		} `json:"created"`
	}
	ends := time.Now().In(time.FixedZone("Almaty", 5*3600)).AddDate(0, 0, 2).Format("2006-01-02T15:04")
	if err := c.json(http.MethodPost, "/assignments", map[string]any{
		"test_id": testID, "examinee_ids": examinees, "time_zone": "Asia/Almaty", "access_method": "link", "ends_at": ends,
	}, &assigned); err != nil {
		return err
	}
	tokens := make([]string, 0, len(assigned.Created))
	for _, a := range assigned.Created {
		u, err := url.Parse(a.Link.URL)
		if err != nil {
			return fmt.Errorf("ссылка назначения %q: %w", a.Link.URL, err)
		}
		if u.Fragment == "" {
			return fmt.Errorf("ссылка назначения %q без токена", a.Link.URL)
		}
		tokens = append(tokens, u.Fragment)
	}
	if len(tokens) != people {
		return fmt.Errorf("назначено %d из %d", len(tokens), people)
	}
	data, err := json.Marshal(map[string]any{"tokens": tokens, "questions": perTest})
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o600); err != nil { //nolint:gosec // G703: путь задаёт scripts/load.sh
		return err
	}
	fmt.Printf("prepare: банк %d+%d вопросов, тестируемых %d, вопросов в попытке %d, %.1f с\n",
		bank, imageBank, people, perTest, time.Since(start).Seconds())
	return nil
}

// mainBook — n вопросов с одним верным из трёх вариантов, только на русском.
func mainBook(n int) func() ([]byte, string, error) {
	return func() ([]byte, string, error) {
		rows := make([][]any, n)
		for i := range rows {
			rows[i] = []any{nil, fmt.Sprintf("Нагрузочный вопрос №%d: какой вариант верный?", i+1), nil, "один",
				fmt.Sprintf("Вариант А-%d", i), fmt.Sprintf("Вариант Б-%d", i), fmt.Sprintf("Вариант В-%d", i),
				nil, nil, nil, strconv.Itoa(i%3 + 1), 1, nil, nil, nil, nil, "да"}
		}
		book, err := fixtures.Book(rows)
		return book, "вопросы.xlsx", err
	}
}

// imageBook — ZIP с вопросами, у каждого своя картинка: её тестируемый запрашивает отдельно.
func imageBook() ([]byte, string, error) {
	rows := make([][]any, imageBank)
	images := map[string][]byte{}
	for i := range rows {
		name := fmt.Sprintf("схема-%d.png", i+1)
		pic, err := fixtures.PNG(i + 1)
		if err != nil {
			return nil, "", err
		}
		images[name] = pic
		rows[i] = []any{nil, fmt.Sprintf("Что изображено на схеме №%d?", i+1), nil, "один",
			"Схема", "Отчёт", "Приказ", nil, nil, nil, "1", 1, nil, name, nil, nil, "да"}
	}
	book, err := fixtures.Book(rows)
	if err != nil {
		return nil, "", err
	}
	data, err := fixtures.Zip(book, images)
	return data, "вопросы.zip", err
}

type client struct {
	http        *http.Client
	api, origin string
}

// importTopic создаёт тему библиотеки и загружает в неё файл импорта: предпросмотр без
// ошибок, затем сохранение (FR-IMP-1…6).
func (c *client) importTopic(name string, file func() ([]byte, string, error)) (int64, error) {
	var topic struct {
		ID int64 `json:"id"`
	}
	if err := c.json(http.MethodPost, "/topics", map[string]any{"name": name}, &topic); err != nil {
		return 0, err
	}
	data, filename, err := file()
	if err != nil {
		return 0, err
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("mode", "add")
	_ = mw.WriteField("topic_id", strconv.FormatInt(topic.ID, 10))
	part, err := mw.CreateFormFile("file", filename) // файл — последним (поля читаются до него)
	if err != nil {
		return 0, err
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	var preview struct {
		ID           int64 `json:"id"`
		FileProblems []any `json:"file_problems"`
	}
	if err := c.do(http.MethodPost, "/imports", mw.FormDataContentType(), &body, &preview); err != nil {
		return 0, err
	}
	var done struct {
		Created int `json:"created_count"`
	}
	if err := c.json(http.MethodPost, fmt.Sprintf("/imports/%d/commit", preview.ID), map[string]any{"excluded_rows": []int{}}, &done); err != nil {
		return 0, err
	}
	if done.Created == 0 {
		return 0, fmt.Errorf("импорт «%s»: ничего не создано", name)
	}
	return topic.ID, nil
}

func (c *client) json(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	return c.do(method, path, "application/json", body, out)
}

func (c *client) do(method, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(context.Background(), method, c.api+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("X-Requested-With", "fetch")
	req.Header.Set("Origin", c.origin)
	res, err := c.http.Do(req) //nolint:gosec // G704: адрес API задаёт scripts/load.sh
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, data)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.Join(fmt.Errorf("%s %s: ответ не JSON", method, path), err)
	}
	return nil
}
