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

// Форматы выгрузки (FR-RE-1).
const (
	FormatPDF  = "pdf"
	FormatXLSX = "xlsx"
)

const (
	contentPDF  = "application/pdf"
	contentXLSX = ContentTypeXLSX
)

// ReportFile — готовый файл выгрузки отчёта.
type ReportFile struct {
	Name        string
	ContentType string
	Data        []byte
}

// exportFormat проверяет формат: выгрузка — с правом reports.export (4.10.3).
func exportFormat(p *auth.Principal, format string) error {
	if !p.Can(auth.PermReportExport) {
		return apierr.ErrForbidden
	}
	if format != FormatPDF && format != FormatXLSX {
		return apierr.FieldErrors(map[string]string{"format": "invalid"})
	}
	return nil
}

// periodText — «01.12.2026 — 10.12.2026» по фильтру отчёта; to в фильтре не включается.
func periodText(f repo.ReportFilter, loc *time.Location) string {
	day := func(t time.Time) string { return t.In(loc).Format("02.01.2006") }
	switch {
	case f.From != nil && f.To != nil:
		return day(*f.From) + " — " + day(f.To.Add(-time.Nanosecond))
	case f.From != nil:
		return "с " + day(*f.From)
	case f.To != nil:
		return "по " + day(f.To.Add(-time.Nanosecond))
	}
	return "за всё время"
}

// PersonalExport — персональный отчёт в PDF или XLSX (FR-RP-1, FR-RE-1): то же, что на экране.
func (s *Reports) PersonalExport(ctx context.Context, p *auth.Principal, m ClientMeta, examineeID int64, f repo.ReportFilter, format string) (ReportFile, error) {
	if err := exportFormat(p, format); err != nil {
		return ReportFile{}, err
	}
	x, items, err := s.personalData(ctx, p, examineeID, &f)
	if err != nil {
		return ReportFile{}, err
	}
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	project := "все проекты"
	if f.ProjectID != 0 {
		project = "—"
		if pr, err := repo.GetProject(ctx, s.auth.pool, f.ProjectID); err == nil {
			project = pr.Name
		}
	}
	title := "Персональный отчёт: " + x.FullName
	meta := [][2]string{
		{"Сотрудник", x.FullName}, {"Логин", x.Login}, {"Клиент", x.ClientName},
	}
	if x.PersonnelNo != nil {
		meta = append(meta, [2]string{"Табельный номер", *x.PersonnelNo})
	}
	job := strings.Join(nonEmpty(x.Position, x.Department), ", ")
	if job == "" {
		job = "—"
	}
	meta = append(meta, [2]string{"Должность и подразделение", job}, [2]string{"Проект", project},
		[2]string{"Период назначений", periodText(f, loc)}, [2]string{"Время", stamp.Zone})

	var out ReportFile
	if format == FormatPDF {
		type section struct {
			Title    string  `json:"title"`
			Status   string  `json:"status"`
			Line     string  `json:"line"`
			Rows     [][]any `json:"rows"`
			Annulled []int   `json:"annulled"`
		}
		sections := make([]section, 0, len(items))
		for _, a := range items {
			sec := section{
				Title: nameOf(a.TestName, a.TestNameKK), Status: assignmentStatusText[a.Status],
				Line: strings.Join(append(append([]string{a.ProjectName}, nonEmpty(a.TrainingGroup)...),
					"назначено "+dt(a.CreatedAt, loc), "попыток "+strconv.Itoa(a.UsedAttempts)+" из "+strconv.Itoa(a.MaxAttempts+a.ExtraAttempts)), " · "),
				Rows: [][]any{}, Annulled: []int{},
			}
			for i, t := range a.Attempts {
				result := "—"
				if t.Status == AttemptFinished {
					result = scoreText(t.Score, t.MaxScore, t.Percent)
				}
				sec.Rows = append(sec.Rows, []any{"попытка № " + strconv.Itoa(t.Number), dt(t.StartedAt, loc),
					spent(t.StartedAt, t.FinishedAt), result, verdictCell(t, loc)})
				if t.AnnulledAt != nil {
					sec.Annulled = append(sec.Annulled, i)
				}
			}
			sections = append(sections, sec)
		}
		data, err := s.docs.PDF(ctx, p, "personal", DocPage{Title: title, Meta: meta}, map[string]any{"items": sections})
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName("Персональный отчёт — "+x.FullName, "pdf"), ContentType: contentPDF, Data: data}
	} else {
		doc, err := newXLSX("Персональный отчёт", title, stamp, loc, meta, "")
		if err != nil {
			return ReportFile{}, err
		}
		if err := doc.table([]string{"Тестирование", "Проект", "Учебная группа", "Назначено", "Статус назначения",
			"Попытка", "Начата", "Завершена", "Затрачено", "Баллы", "Из баллов", "%", "Итог", "Аннулирован"},
			[]float64{30, 24, 16, 16, 18, 9, 16, 16, 12, 9, 10, 8, 10, 40}); err != nil {
			return ReportFile{}, err
		}
		for _, a := range items {
			head := []any{nameOf(a.TestName, a.TestNameKK), a.ProjectName, deref(a.TrainingGroup), a.CreatedAt, assignmentStatusText[a.Status]}
			if len(a.Attempts) == 0 {
				if err := doc.add(head, false); err != nil {
					return ReportFile{}, err
				}
			}
			for _, t := range a.Attempts {
				var finished any
				if t.FinishedAt != nil {
					finished = *t.FinishedAt
				}
				row := append(append([]any{}, head...), t.Number, t.StartedAt, finished, spent(t.StartedAt, t.FinishedAt),
					num(t.Score), num(t.MaxScore), num(t.Percent), verdictText(t.Status, t.Passed),
					annulText(t.AnnulledAt, t.AnnulledByName, t.AnnulReason, loc))
				if err := doc.add(row, t.AnnulledAt != nil); err != nil {
					return ReportFile{}, err
				}
			}
		}
		data, err := doc.bytes()
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName("Персональный отчёт — "+x.FullName, "xlsx"), ContentType: contentXLSX, Data: data}
	}
	return out, s.logAs(ctx, p, m, ReportPersonal, reportParams(f), format)
}

// inLang — текст на языке попытки, без него — на другом с пометкой (FR-LANG-7).
func inLang(ru, kk *string, lang string) (string, bool) {
	main, other := ru, kk
	if lang == "kk" {
		main, other = kk, ru
	}
	if main != nil && *main != "" {
		return *main, false
	}
	if other != nil {
		return *other, true
	}
	return "", false
}

// attemptMeta — шапка детализации: то же, что карточка попытки на экране.
func attemptMeta(a repo.AttemptRow, loc *time.Location, zone string) [][2]string {
	job := strings.Join(nonEmpty(a.Position, a.Department), " · ")
	if job == "" {
		job = "—"
	}
	finished := "идёт"
	if a.FinishedAt != nil {
		finished = dt(*a.FinishedAt, loc)
		if a.FinishReason != nil {
			finished += " · " + finishReasonText[*a.FinishReason]
		}
	}
	result := "—"
	if a.Status == AttemptFinished {
		result = scoreText(a.Score, a.MaxScore, a.Percent) + " · " + verdictText(a.Status, a.Passed)
	}
	threshold := fmtNum(a.PassScore) + " %"
	if a.PassMode == "points" {
		threshold = fmtNum(a.PassScore) + " баллов"
	}
	meta := [][2]string{
		{"Сотрудник", a.FullName + " (" + a.Login + ")"},
		{"Должность и подразделение на момент попытки", job},
		{"Тестирование", nameOf(a.TestName, a.TestNameKK)},
		{"Клиент и проект", a.ClientName + " · " + a.ProjectName},
	}
	if a.TrainingGroup != nil {
		meta = append(meta, [2]string{"Учебная группа", *a.TrainingGroup})
	}
	return append(meta,
		[2]string{"Язык попытки", langText[a.Lang]},
		[2]string{"Начата", dt(a.StartedAt, loc)},
		[2]string{"Завершена", finished},
		[2]string{"Затрачено", spent(a.StartedAt, a.FinishedAt)},
		[2]string{"Результат", result},
		[2]string{"Проходной порог", threshold},
		[2]string{"Время", zone},
	)
}

// Правильные ответы в выгрузке (решение 125): по умолчанию файл без них — его можно пересылать,
// например для аналитики; с ними — только по явному выбору, с правом «Правильные ответы»,
// с красной меткой на каждой странице и листе и пометкой в журнале выгрузок.
const answersMark = "Содержит правильные ответы — не пересылать"

func answersWarning(answers bool) string {
	if answers {
		return answersMark
	}
	return ""
}

// answersAllowed — выгрузка с правильными ответами только с правом на них (4.10.3).
func answersAllowed(p *auth.Principal, answers bool) error {
	if answers && !p.Can(auth.PermAttemptCorrect) {
		return apierr.ErrForbidden
	}
	return nil
}

// stripAnswers убирает из детализации правильные варианты, пояснения и баллы за вопрос: по баллам
// и выбору тестируемого правильный ответ на верно отвеченный вопрос выводится (решение 125).
// Итог попытки остаётся в шапке.
func stripAnswers(a *AttemptReview) {
	a.ShowCorrect = false
	for i := range a.Questions {
		q := &a.Questions[i]
		q.Explanation, q.ExplanationKK, q.Score = nil, nil, nil
		for j := range q.Options {
			q.Options[j].Correct = false
		}
	}
}

// AttemptExport — детализация попытки в PDF или XLSX (FR-RP-3, FR-RE-1): вопросы в порядке
// выдачи на языке попытки; правильные варианты и пояснения — только с answers (решение 125).
func (s *Reports) AttemptExport(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, format string, answers bool) (ReportFile, error) {
	if err := exportFormat(p, format); err != nil {
		return ReportFile{}, err
	}
	if err := answersAllowed(p, answers); err != nil {
		return ReportFile{}, err
	}
	a, err := s.attemptData(ctx, p, id)
	if err != nil {
		return ReportFile{}, err
	}
	if !answers {
		stripAnswers(&a)
	}
	warning := answersWarning(answers)
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	title := "Попытка № " + strconv.Itoa(a.Number) + " — " + a.FullName
	meta := attemptMeta(a.AttemptRow, loc, stamp.Zone)
	annul := annulText(a.AnnulledAt, a.AnnulledByName, a.AnnulReason, loc)
	finished := a.Status == AttemptFinished
	base := "Попытка № " + strconv.Itoa(a.Number) + " — " + a.FullName

	var out ReportFile
	if format == FormatPDF {
		type option struct {
			T        string `json:"t"`
			Selected bool   `json:"selected"`
			Correct  bool   `json:"correct"`
		}
		type question struct {
			Title       string      `json:"title"`
			Tags        string      `json:"tags"`
			Full        *bool       `json:"full"`
			Fallback    bool        `json:"fallback"`
			Text        []pdf.Block `json:"text"`
			Options     []option    `json:"options"`
			Explanation []pdf.Block `json:"explanation"`
			Images      int         `json:"images"`
		}
		qs := make([]question, 0, len(a.Questions))
		for _, q := range a.Questions {
			text, fallback := inLang(q.Text, q.TextKK, a.Lang)
			tags := []string{questionStatusText[q.Status]}
			var full *bool
			if finished && q.Score != nil {
				tags = append(tags, "Баллы: "+fmtNum(*q.Score)+" из "+fmtNum(q.Weight))
				ok := *q.Score >= q.Weight
				full = &ok
			} else if !a.ShowCorrect {
				tags = append(tags, "Вес: "+fmtNum(q.Weight))
			}
			if q.Flagged {
				tags = append(tags, "Отмечен «вернуться позже»")
			}
			tags = append(tags, "вопрос № "+strconv.FormatInt(q.QuestionID, 10)+" в банке")
			item := question{
				Title: "Вопрос " + strconv.Itoa(q.Position), Tags: strings.Join(tags, " · "), Full: full,
				Fallback: fallback, Text: pdf.Markdown(text), Options: []option{}, Images: len(q.ImageIDs),
			}
			for _, o := range q.Options {
				t, _ := inLang(o.Text, o.TextKK, a.Lang)
				item.Options = append(item.Options, option{T: t, Selected: o.Selected, Correct: o.Correct})
			}
			if a.ShowCorrect {
				if e, _ := inLang(q.Explanation, q.ExplanationKK, a.Lang); e != "" {
					item.Explanation = pdf.Markdown(e)
				}
			}
			qs = append(qs, item)
		}
		var annulled any
		if annul != "" {
			annulled = annul
		}
		data, err := s.docs.PDF(ctx, p, "attempt", DocPage{Title: title, Meta: meta, Warning: warning},
			map[string]any{"annulled": annulled, "show_correct": a.ShowCorrect, "questions": qs})
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "pdf"), ContentType: contentPDF, Data: data}
	} else {
		if annul != "" {
			meta = append(meta, [2]string{"Аннулирован", annul})
		}
		doc, err := newXLSX("Попытка", title, stamp, loc, meta, warning)
		if err != nil {
			return ReportFile{}, err
		}
		head := []string{"№", "Состояние", "Вопрос", "Варианты", "Вес"}
		widths := []float64{5, 12, 50, 50, 8}
		if a.ShowCorrect {
			head = []string{"№", "Состояние", "Вопрос", "Варианты", "Баллы", "Вес", "Пояснение"}
			widths = []float64{5, 12, 50, 50, 8, 8, 40}
		}
		if err := doc.table(head, widths); err != nil {
			return ReportFile{}, err
		}
		for _, q := range a.Questions {
			text, _ := inLang(q.Text, q.TextKK, a.Lang)
			var opts []string
			for _, o := range q.Options {
				t, _ := inLang(o.Text, o.TextKK, a.Lang)
				var marks []string
				if o.Selected {
					marks = append(marks, "выбран")
				}
				if o.Correct {
					marks = append(marks, "правильный")
				}
				if len(marks) > 0 {
					t += " — " + strings.Join(marks, ", ")
				}
				opts = append(opts, "• "+t)
			}
			row := []any{q.Position, questionStatusText[q.Status], pdf.Plain(text), strings.Join(opts, "\n"), num(&q.Weight)}
			if a.ShowCorrect {
				var score any
				if finished {
					score = num(q.Score)
				}
				e, _ := inLang(q.Explanation, q.ExplanationKK, a.Lang)
				row = []any{q.Position, questionStatusText[q.Status], pdf.Plain(text), strings.Join(opts, "\n"), score, num(&q.Weight), pdf.Plain(e)}
			}
			if err := doc.add(row, a.AnnulledAt != nil); err != nil {
				return ReportFile{}, err
			}
		}
		data, err := doc.bytes()
		if err != nil {
			return ReportFile{}, err
		}
		out = ReportFile{Name: fileName(base, "xlsx"), ContentType: contentXLSX, Data: data}
	}
	params := map[string]any{"attempt_id": id}
	if answers {
		params["answers"] = true
	}
	return out, s.logAs(ctx, p, m, ReportAttempt, params, format)
}

// MyResultsExport — свои результаты тестируемого в PDF (FR-RP-4): в объёме настроек показа
// результата (FR-T-10), аннулированные — с пометкой без баллов. Только PDF.
func (s *Reports) MyResultsExport(ctx context.Context, p *auth.Principal, m ClientMeta) (ReportFile, error) {
	list, err := s.myResultsData(ctx, p)
	if err != nil {
		return ReportFile{}, err
	}
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	rows, annulled := [][]any{}, []int{}
	for i, r := range list {
		var result, verdict any = "—", "—"
		switch {
		case r.Annulled:
			verdict = tone("Результат аннулирован", "annulled")
			annulled = append(annulled, i)
		case r.Status != AttemptFinished:
			verdict = "Идёт"
		case r.Visibility == ResultNone:
			result = "сообщит организатор"
		default:
			result = scoreText(r.Score, r.MaxScore, r.Percent)
			if r.Passed != nil && *r.Passed {
				verdict = tone("Пройдено", "ok")
			} else {
				verdict = tone("Не пройдено", "bad")
			}
		}
		rows = append(rows, []any{nameOf(r.Name, r.NameKK), strconv.Itoa(r.Number), optDT(r.FinishedAt, loc), result, verdict})
	}
	meta := [][2]string{{"Сотрудник", p.FullName}, {"Логин", p.Login}, {"Время", stamp.Zone}}
	data, err := s.docs.PDF(ctx, p, "my_results", DocPage{Title: "Мои результаты", Meta: meta},
		map[string]any{"rows": rows, "annulled": annulled})
	if err != nil {
		return ReportFile{}, err
	}
	return ReportFile{Name: fileName("Мои результаты — "+p.FullName, "pdf"), ContentType: contentPDF, Data: data},
		s.logAs(ctx, p, m, ReportMine, nil, FormatPDF)
}

func nonEmpty(vals ...*string) []string {
	var out []string
	for _, v := range vals {
		if v != nil && strings.TrimSpace(*v) != "" {
			out = append(out, *v)
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
