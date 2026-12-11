package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/pdf"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// MaxExportRows — сколько строк таблицы тестируемых собирается в файл сразу. Больше —
// фоновая выгрузка (FR-RE-4, v1.1); до неё — отказ с просьбой сузить отбор (решение 124).
// Переменная — чтобы тест проверил отказ без тысяч назначений.
var MaxExportRows = 5000

// pctText — процент из сотых долей: «58,33 %» или «—».
func pctText(h *int64) string {
	if h == nil {
		return "—"
	}
	return fmtNum(*h) + " %"
}

// statsPDF — строка сводки в PDF: тестирование, счётчики, средний, медиана, распределение.
func statsPDF(s TestStats, title any) []any {
	var d any = "—"
	if s.Attempts > 0 {
		d = map[string]any{"dist": s.Distribution}
	}
	return []any{title, strconv.Itoa(s.Assigned), strconv.Itoa(s.Started), strconv.Itoa(s.Finished),
		strconv.Itoa(s.Passed), strconv.Itoa(s.Annulled), pctText(s.Mean), pctText(s.Median), d}
}

var statsHead = []string{"Тестирование", "Назначено", "Начали", "Завершили", "Сдали", "Аннулировано", "Средний", "Медиана", "Распределение"}

const statsHint = "Назначено, начали, завершили и сдали — число назначений; аннулировано — попыток. Средний, медиана и " +
	"распределение — по действительным завершённым попыткам. Период — по дате назначения."

// statsXLSX — сводка на листе: счётчики числами, распределение — по колонке на каждые 10 %.
func statsXLSX(doc *xlsxDoc, tests []TestStats, total TestStats) error {
	head := []string{"Тестирование", "Назначено", "Начали", "Завершили", "Сдали", "Аннулировано попыток",
		"Попыток в расчёте", "Средний, %", "Медиана, %"}
	widths := []float64{36, 11, 9, 11, 8, 13, 11, 11, 11}
	for i := range Buckets {
		to := i*10 + 9
		if i == Buckets-1 {
			to = 100
		}
		head, widths = append(head, strconv.Itoa(i*10)+"–"+strconv.Itoa(to)+" %"), append(widths, 9)
	}
	if err := doc.table(head, widths); err != nil {
		return err
	}
	row := func(s TestStats, name string) []any {
		r := []any{name, s.Assigned, s.Started, s.Finished, s.Passed, s.Annulled, s.Attempts, num(s.Mean), num(s.Median)}
		for _, n := range s.Distribution {
			r = append(r, n)
		}
		return r
	}
	for _, s := range tests {
		if err := doc.add(row(s, nameOf(s.TestName, s.TestNameKK)), false); err != nil {
			return err
		}
	}
	if len(tests) > 1 {
		return doc.addTotal(row(total, "Итого"))
	}
	return nil
}

// briefText — последний или лучший результат: «58,33 % · Сдал», вторая строка — дата.
func briefText(b *repo.AttemptBrief, loc *time.Location) any {
	if b == nil {
		return "—"
	}
	v, tone := "Не сдал", "bad"
	if b.Passed {
		v, tone = "Сдал", "ok"
	}
	return map[string]any{"t": fmtNum(b.Percent) + " % · " + v, "tone": tone, "sub": dt(b.FinishedAt, loc)}
}

// examineeRows — таблица тестируемых целиком (FR-RJ-2) с отбором и сортировкой экрана.
func (s *Reports) examineeRows(ctx context.Context, f repo.ReportFilter) ([]repo.ReportRow, error) {
	limit := MaxExportRows
	f.Page = repo.Page{Limit: limit, Offset: 0}
	list, total, err := repo.ReportRows(ctx, s.auth.pool, s.auth.now(), f)
	if err != nil {
		return nil, err
	}
	if total > limit {
		return nil, apierr.ErrExportTooLarge.WithDetails(map[string]any{"rows": total, "limit": limit})
	}
	return list, nil
}

// rowsPDF — таблица тестируемых в PDF; withTest — колонка тестирования (в отчёте по проекту).
func rowsPDF(list []repo.ReportRow, withTest bool, loc *time.Location) (head []string, columns []float64, rows [][]any) {
	head = []string{"Тестируемый", "Подразделение"}
	columns = []float64{2.2, 1.6}
	if withTest {
		head, columns = append(head, "Тестирование"), append(columns, 1.8)
	}
	head = append(head, "Последний результат", "Лучший результат", "Попытки", "Статус назначения")
	columns = append(columns, 1.5, 1.5, 1.2, 1.3)
	rows = [][]any{}
	for _, r := range list {
		row := []any{
			map[string]any{"t": r.FullName, "sub": strings.Join(append([]string{r.Login}, nonEmpty(r.TrainingGroup)...), " · ")},
			map[string]any{"t": orDash(r.Department), "sub": deref(r.Position)},
		}
		if withTest {
			row = append(row, nameOf(r.TestName, r.TestNameKK))
		}
		attempts := map[string]any{"t": "попыток " + strconv.Itoa(r.UsedAttempts) + " из " + strconv.Itoa(r.MaxAttempts+r.ExtraAttempts)}
		if r.Annulled > 0 {
			attempts = map[string]any{"t": attempts["t"], "sub": "аннулировано: " + strconv.Itoa(r.Annulled)}
		}
		row = append(row, briefText(r.Last, loc), briefText(r.Best, loc), attempts, assignmentStatusText[r.Status])
		rows = append(rows, row)
	}
	return head, columns, rows
}

// rowsXLSX — таблица тестируемых на листе: результаты числами, по колонке на значение.
func rowsXLSX(doc *xlsxDoc, list []repo.ReportRow, withTest bool) error {
	head := []string{"Тестируемый", "Логин", "Учебная группа", "Подразделение", "Должность"}
	widths := []float64{30, 18, 16, 22, 22}
	if withTest {
		head, widths = append(head, "Тестирование"), append(widths, 30)
	}
	head = append(head, "Последний, %", "Последний: баллы", "Последний: из", "Последний: итог", "Последний: завершена",
		"Лучший, %", "Лучший: итог", "Лучший: завершена", "Попыток использовано", "Попыток всего", "Аннулировано попыток", "Статус назначения")
	widths = append(widths, 11, 11, 11, 11, 16, 11, 11, 16, 12, 10, 12, 20)
	if err := doc.table(head, widths); err != nil {
		return err
	}
	verdict := func(b *repo.AttemptBrief) any {
		if b == nil {
			return nil
		}
		if b.Passed {
			return "Сдал"
		}
		return "Не сдал"
	}
	for _, r := range list {
		row := []any{r.FullName, r.Login, deref(r.TrainingGroup), deref(r.Department), deref(r.Position)}
		if withTest {
			row = append(row, nameOf(r.TestName, r.TestNameKK))
		}
		if b := r.Last; b != nil {
			row = append(row, num(&b.Percent), num(&b.Score), num(&b.MaxScore), verdict(b), b.FinishedAt)
		} else {
			row = append(row, nil, nil, nil, nil, nil)
		}
		if b := r.Best; b != nil {
			row = append(row, num(&b.Percent), verdict(b), b.FinishedAt)
		} else {
			row = append(row, nil, nil, nil)
		}
		row = append(row, r.UsedAttempts, r.MaxAttempts+r.ExtraAttempts, r.Annulled, assignmentStatusText[r.Status])
		if err := doc.add(row, false); err != nil {
			return err
		}
	}
	return nil
}

// filterMeta — параметры отбора в шапке выгрузки: как на экране.
func filterMeta(f repo.ReportFilter, loc *time.Location, testName string) [][2]string {
	meta := [][2]string{{"Период назначений", periodText(f, loc)}}
	if f.TrainingGroup != "" {
		meta = append(meta, [2]string{"Учебная группа", f.TrainingGroup})
	}
	if f.Department != "" {
		meta = append(meta, [2]string{"Подразделение", f.Department})
	}
	var table []string
	if testName != "" {
		table = append(table, "тестирование «"+testName+"»")
	}
	if f.Status != "" {
		table = append(table, "статус «"+assignmentStatusText[f.Status]+"»")
	}
	if f.Query != "" {
		table = append(table, "поиск «"+f.Query+"»")
	}
	if len(table) > 0 {
		meta = append(meta, [2]string{"Отбор тестируемых", strings.Join(table, ", ")})
	}
	return meta
}

// ProjectExport — отчёт по проекту в PDF или XLSX (FR-RJ-1, FR-RJ-2, FR-RE-1): сводка по
// тестированиям и таблица тестируемых с отбором и сортировкой экрана, без разбиения на страницы.
func (s *Reports) ProjectExport(ctx context.Context, p *auth.Principal, m ClientMeta, projectID int64, f repo.ReportFilter, format string) (ReportFile, error) {
	if err := exportFormat(p, format); err != nil {
		return ReportFile{}, err
	}
	if !p.Can(auth.PermReportProject) {
		return ReportFile{}, apierr.ErrForbidden
	}
	pr, err := s.visibleProject(ctx, p, projectID)
	if err != nil {
		return ReportFile{}, err
	}
	f.ProjectID, f.ClientID = projectID, 0
	f.All, f.IDs = p.ClientScope()
	// Сводка — по всему проекту, без отбора таблицы (тестирование, статус, поиск).
	sf := f
	sf.TestID, sf.Status, sf.Query = 0, "", ""
	assignments, scores, err := repo.Stats(ctx, s.auth.pool, sf)
	if err != nil {
		return ReportFile{}, err
	}
	tests, total := aggregateStats(assignments, scores)
	list, err := s.examineeRows(ctx, f)
	if err != nil {
		return ReportFile{}, err
	}
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	testFilter := ""
	for _, t := range tests {
		if t.TestID == f.TestID {
			testFilter = nameOf(t.TestName, t.TestNameKK)
		}
	}
	title := "Отчёт по проекту «" + pr.Name + "»"
	meta := append([][2]string{{"Клиент", pr.ClientName}, {"Проект", pr.Name}}, filterMeta(f, loc, testFilter)...)
	meta = append(meta, [2]string{"Время", stamp.Zone})
	base := "Отчёт по проекту — " + pr.Name

	var out ReportFile
	if format == FormatPDF {
		summary := [][]any{}
		for _, t := range tests {
			summary = append(summary, statsPDF(t, nameOf(t.TestName, t.TestNameKK)))
		}
		if len(tests) > 1 {
			summary = append(summary, statsPDF(total, map[string]string{"t": "Итого", "tone": "strong"}))
		}
		head, columns, rows := rowsPDF(list, f.TestID == 0, loc)
		data, err := s.docs.PDF(ctx, p, "group", DocPage{Title: title, Meta: meta, Landscape: true}, map[string]any{
			"summary": summary, "summary_head": statsHead, "hint": statsHint,
			"rows_title": "Тестируемые (" + strconv.Itoa(len(list)) + ")", "rows_head": head, "rows_columns": columns, "rows": rows,
			"questions": nil,
		})
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "pdf"), ContentType: contentPDF, Data: data}
	} else {
		doc, err := newXLSX("Сводка", title, stamp, loc, meta, "")
		if err != nil {
			return ReportFile{}, err
		}
		if err := statsXLSX(doc, tests, total); err != nil {
			return ReportFile{}, err
		}
		if err := doc.sheetNext("Тестируемые", "Тестируемые: "+pr.Name); err != nil {
			return ReportFile{}, err
		}
		if err := rowsXLSX(doc, list, f.TestID == 0); err != nil {
			return ReportFile{}, err
		}
		data, err := doc.bytes()
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "xlsx"), ContentType: contentXLSX, Data: data}
	}
	return out, s.logAs(ctx, p, m, ReportProject, reportParams(f), format)
}

// questionText — текст вопроса аналитики: русский, без него — казахский, как на экране.
func questionText(ru, kk *string) string {
	if ru != nil && *ru != "" {
		return *ru
	}
	return deref(kk)
}

// questionShare — доля набранных баллов в сотых долях процента (как score_percent в API).
func questionShare(q repo.QuestionStat) *int64 {
	if q.Issued == 0 || q.Weight == 0 {
		return nil
	}
	v := (q.ScoreSum*10000 + q.Weight*int64(q.Issued)/2) / (q.Weight * int64(q.Issued))
	return &v
}

// chosenText — «— 12 (40 %)»: сколько раз выбран вариант и доля от ответивших.
func chosenText(o repo.OptionStat, answered int) string {
	t := strconv.Itoa(o.Chosen)
	if answered > 0 {
		share := (int64(o.Chosen)*10000 + int64(answered)/2) / int64(answered)
		t += " (" + fmtNum(share) + " %)"
	}
	return t
}

const (
	questionsHint = "По действительным завершённым попыткам, в которых вопрос был выдан; сначала самые трудные. " +
		"Для вариантов — сколько раз выбран и доля от ответивших; правильные отмечены."
	questionsHintNoAnswers = "По действительным завершённым попыткам, в которых вопрос был выдан; сначала самые трудные. " +
		"Для вариантов — сколько раз выбран и доля от ответивших; правильные варианты в файл не включены."
)

// TestExport — результаты тестирования в PDF или XLSX (FR-RJ-7, FR-RE-1): сводка, таблица
// тестируемых и аналитика вопросов (FR-RJ-5) — только с правом «Аналитика вопросов».
func (s *Reports) TestExport(ctx context.Context, p *auth.Principal, m ClientMeta, testID int64, f repo.ReportFilter, format string, answers bool) (ReportFile, error) {
	if err := exportFormat(p, format); err != nil {
		return ReportFile{}, err
	}
	// Правильные варианты есть только в аналитике вопросов: без права на неё выбирать нечего.
	if err := answersAllowed(p, answers); err != nil {
		return ReportFile{}, err
	}
	if answers && !p.Can(auth.PermReportQuestionStats) {
		return ReportFile{}, apierr.ErrForbidden
	}
	warning := answersWarning(answers)
	if !p.Can(auth.PermReportProject) {
		return ReportFile{}, apierr.ErrForbidden
	}
	x, err := s.visibleTest(ctx, p, testID)
	if err != nil {
		return ReportFile{}, err
	}
	f.TestID, f.ProjectID, f.ClientID = testID, 0, 0
	f.All, f.IDs = p.ClientScope()
	sf := f
	sf.Status, sf.Query = "", ""
	assignments, scores, err := repo.Stats(ctx, s.auth.pool, sf)
	if err != nil {
		return ReportFile{}, err
	}
	_, stats := aggregateStats(assignments, scores)
	list, err := s.examineeRows(ctx, f)
	if err != nil {
		return ReportFile{}, err
	}
	var questions []repo.QuestionStat
	withQuestions := p.Can(auth.PermReportQuestionStats)
	if withQuestions {
		if questions, err = repo.QuestionStats(ctx, s.auth.pool, sf); err != nil {
			return ReportFile{}, err
		}
		sortQuestionStats(questions)
		if !answers {
			for i := range questions {
				for j := range questions[i].Options {
					questions[i].Options[j].Correct = false
				}
			}
		}
	}
	hint := questionsHintNoAnswers
	if answers {
		hint = questionsHint
	}
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	name := nameOf(x.Name, x.NameKK)
	title := "Результаты тестирования «" + name + "»"
	meta := append([][2]string{{"Клиент", x.ClientName}, {"Проект", x.ProjectName}, {"Тестирование", name}},
		filterMeta(f, loc, "")...)
	meta = append(meta, [2]string{"Время", stamp.Zone})
	base := "Результаты тестирования — " + name
	stats.TestName, stats.TestNameKK = x.Name, x.NameKK

	var out ReportFile
	if format == FormatPDF {
		summary := [][]any{}
		if stats.Assigned > 0 {
			summary = append(summary, statsPDF(stats, name))
		}
		head, columns, rows := rowsPDF(list, false, loc)
		var qs any
		if withQuestions {
			type option struct {
				T       string `json:"t"`
				Correct bool   `json:"correct"`
			}
			type question struct {
				Text    []pdf.Block `json:"text"`
				Options []option    `json:"options"`
				Nums    []string    `json:"nums"`
			}
			items := []question{}
			for _, q := range questions {
				item := question{Text: pdf.Markdown(questionText(q.Text, q.TextKK)), Options: []option{}}
				for _, o := range q.Options {
					t := questionText(o.Text, o.TextKK) + " — " + chosenText(o, q.Answered)
					if o.Correct {
						t += " · правильный"
					}
					item.Options = append(item.Options, option{T: t, Correct: o.Correct})
				}
				partial := "—"
				if q.Type == "multi" {
					partial = strconv.Itoa(q.Partial)
				}
				item.Nums = []string{strconv.Itoa(q.Issued), strconv.Itoa(q.Correct), partial,
					strconv.Itoa(q.Issued - q.Answered), pctText(questionShare(q))}
				items = append(items, item)
			}
			qs = map[string]any{"hint": hint, "items": items}
		}
		data, err := s.docs.PDF(ctx, p, "group", DocPage{Title: title, Meta: meta, Landscape: true, Warning: warning}, map[string]any{
			"summary": summary, "summary_head": statsHead, "hint": statsHint,
			"rows_title": "Тестируемые (" + strconv.Itoa(len(list)) + ")", "rows_head": head, "rows_columns": columns, "rows": rows,
			"questions": qs,
		})
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "pdf"), ContentType: contentPDF, Data: data}
	} else {
		doc, err := newXLSX("Сводка", title, stamp, loc, meta, warning)
		if err != nil {
			return ReportFile{}, err
		}
		if err := statsXLSX(doc, []TestStats{stats}, stats); err != nil {
			return ReportFile{}, err
		}
		if err := doc.sheetNext("Тестируемые", "Тестируемые: "+name); err != nil {
			return ReportFile{}, err
		}
		if err := rowsXLSX(doc, list, false); err != nil {
			return ReportFile{}, err
		}
		if withQuestions {
			if err := doc.sheetNext("Вопросы", "Аналитика вопросов: "+name); err != nil {
				return ReportFile{}, err
			}
			if err := questionsXLSX(doc, questions); err != nil {
				return ReportFile{}, err
			}
		}
		data, err := doc.bytes()
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "xlsx"), ContentType: contentXLSX, Data: data}
	}
	params := reportParams(f)
	if answers {
		params["answers"] = true
	}
	return out, s.logAs(ctx, p, m, ReportTest, params, format)
}

// questionsXLSX — аналитика вопросов на листе: строка на вопрос, варианты — в одной ячейке.
func questionsXLSX(doc *xlsxDoc, questions []repo.QuestionStat) error {
	if err := doc.table([]string{"Вопрос в банке", "Вопрос", "Тип", "Вес", "Выдан", "Ответили", "Верно", "Частично",
		"Без ответа", "Баллы, %", "Варианты: сколько раз выбран"}, []float64{10, 50, 12, 7, 8, 10, 8, 9, 10, 10, 60}); err != nil {
		return err
	}
	for _, q := range questions {
		var opts []string
		for _, o := range q.Options {
			t := "• " + questionText(o.Text, o.TextKK) + " — " + chosenText(o, q.Answered)
			if o.Correct {
				t += " · правильный"
			}
			opts = append(opts, t)
		}
		kind, partial := "один ответ", any(nil)
		if q.Type == "multi" {
			kind, partial = "несколько", q.Partial
		}
		row := []any{q.QuestionID, pdf.Plain(questionText(q.Text, q.TextKK)), kind, num(&q.Weight), q.Issued, q.Answered,
			q.Correct, partial, q.Issued - q.Answered, num(questionShare(q)), strings.Join(opts, "\n")}
		if err := doc.add(row, false); err != nil {
			return err
		}
	}
	return nil
}
