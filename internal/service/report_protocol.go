package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// ReportProtocol — тип выгрузки протокола в журнале (FR-RA-3).
const ReportProtocol = "protocol"

// noGroup — подпись строк без учебной группы.
const noGroup = "Без учебной группы"

// ProtocolExport — протокол проверки знаний по тестированию (FR-RE-5, решение 129), только PDF.
// Строится по тем же данным, что таблица на вкладке «Результаты» (FR-RJ-7), без аналитики
// вопросов: отбор — период назначений, учебная группа и подразделение. Строка — сотрудник
// (назначение) с лучшим действительным результатом; должность и подразделение — на момент
// этой попытки. Сотрудники сгруппированы по учебным группам, если они есть. Внизу — строки
// для подписей комиссии.
func (s *Reports) ProtocolExport(ctx context.Context, p *auth.Principal, m ClientMeta, testID int64, f repo.ReportFilter) (ReportFile, error) {
	if !p.Can(auth.PermProtocol) {
		return ReportFile{}, apierr.ErrForbidden
	}
	x, err := s.visibleTest(ctx, p, testID)
	if err != nil {
		return ReportFile{}, err
	}
	f.TestID, f.ProjectID, f.ClientID = testID, 0, 0
	f.Status, f.Query, f.Sort = "", "", repo.Sort{}
	f.All, f.IDs = p.ClientScope()
	list, err := s.examineeRows(ctx, f)
	if err != nil {
		return ReportFile{}, err
	}
	stamp := s.docs.Stamp(ctx, p)
	loc := stamp.Loc
	name := nameOf(x.Name, x.NameKK)
	body := protocolBody(list, loc)
	meta := [][2]string{{"Клиент", x.ClientName}, {"Проект", x.ProjectName}, {"Тестирование", name}}
	if x.Version != nil && x.SoftwareShortName != nil {
		meta = append(meta, [2]string{"Версия ПО", *x.SoftwareShortName + " " + VersionLabel(x.Version.Major, x.Version.Minor, x.Version.Release)})
	}
	group := "все"
	if f.TrainingGroup != "" {
		group = f.TrainingGroup
	}
	meta = append(meta, [2]string{"Учебная группа", group})
	if f.Department != "" {
		meta = append(meta, [2]string{"Подразделение", f.Department})
	}
	if f.From != nil || f.To != nil {
		meta = append(meta, [2]string{"Период назначений", periodText(f, loc)})
	}
	meta = append(meta, [2]string{"Даты проведения", body.dates}, [2]string{"Проходной порог", passText(x.PassMode, x.PassScore)},
		[2]string{"Время", stamp.Zone})
	data, err := s.docs.PDF(ctx, p, "protocol", DocPage{Title: "Протокол проверки знаний", Meta: meta, Requisites: true}, body.json())
	if err != nil {
		return ReportFile{}, err
	}
	base := "Протокол — " + name
	if f.TrainingGroup != "" {
		base += " — " + f.TrainingGroup
	}
	out := ReportFile{Name: fileName(base, "pdf"), ContentType: contentPDF, Data: data}
	return out, s.logAs(ctx, p, m, ReportProtocol, reportParams(f), FormatPDF)
}

// passText — проходной порог: «70 %» или «12 баллов».
func passText(mode string, score float64) string {
	v := strings.Replace(strconv.FormatFloat(score, 'f', -1, 64), ".", ",", 1)
	if mode == "percent" {
		return v + " %"
	}
	return v + " баллов"
}

// protocolGroup — учебная группа протокола со строками таблицы.
type protocolGroup struct {
	Title    string  `json:"title"`
	Rows     [][]any `json:"rows"`
	Annulled []int   `json:"annulled"` // номера строк группы с аннулированным результатом
}

type protocol struct {
	groups  []protocolGroup
	totals  [][2]string
	dates   string
	grouped bool
}

func (b protocol) json() map[string]any {
	return map[string]any{
		"head":    []string{"№", "Сотрудник", "Должность, подразделение", "Дата", "Баллы", "%", "Итог"},
		"groups":  b.groups,
		"grouped": b.grouped,
		"totals":  b.totals,
		"signers": []string{"Председатель комиссии", "Член комиссии", "Член комиссии"},
	}
}

// protocolBody раскладывает строки по учебным группам (по алфавиту, без группы — в конце),
// внутри — по ФИО; номер сквозной.
func protocolBody(list []repo.ReportRow, loc *time.Location) protocol {
	key := func(r repo.ReportRow) string { return strings.TrimSpace(deref(r.TrainingGroup)) }
	slices.SortStableFunc(list, func(a, b repo.ReportRow) int {
		ga, gb := key(a), key(b)
		switch {
		case ga == gb:
			return strings.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName))
		case ga == "":
			return 1
		case gb == "":
			return -1
		}
		return strings.Compare(strings.ToLower(ga), strings.ToLower(gb))
	})
	var (
		out                                   protocol
		passed, failed, annulled, notFinished int
		first, last                           *time.Time
		current                               = "\x00"
	)
	for i, r := range list {
		if g := key(r); g != current || len(out.groups) == 0 {
			title := "Учебная группа: " + g
			if g == "" {
				title = noGroup
			}
			out.groups = append(out.groups, protocolGroup{Title: title, Rows: [][]any{}, Annulled: []int{}})
			current = g
		}
		grp := &out.groups[len(out.groups)-1]
		person := map[string]any{"t": r.FullName, "sub": r.Login}
		position, department := r.Position, r.Department
		row := []any{strconv.Itoa(i + 1), person}
		if b := r.Best; b != nil {
			position, department = b.Position, b.Department
			verdict := map[string]any{"t": "Не сдал", "tone": "bad"}
			if b.Passed {
				verdict = map[string]any{"t": "Сдал", "tone": "ok"}
				passed++
			} else {
				failed++
			}
			if r.Annulled > 0 {
				verdict["sub"] = "аннулировано попыток: " + strconv.Itoa(r.Annulled)
			}
			at := b.FinishedAt
			if first == nil || at.Before(*first) {
				first = &at
			}
			if last == nil || at.After(*last) {
				last = &at
			}
			row = append(row, jobText(position, department), at.In(loc).Format("02.01.2006"),
				fmtNum(b.Score)+" из "+fmtNum(b.MaxScore), fmtNum(b.Percent), verdict)
		} else {
			verdict := map[string]any{"t": assignmentStatusText[r.Status], "tone": "muted"}
			if r.Annulled > 0 {
				verdict = map[string]any{"t": "Аннулирован", "tone": "annulled"}
				grp.Annulled = append(grp.Annulled, len(grp.Rows))
				annulled++
			} else {
				notFinished++
			}
			row = append(row, jobText(position, department), "—", "—", "—", verdict)
		}
		grp.Rows = append(grp.Rows, row)
	}
	out.grouped = len(out.groups) > 1 || (len(out.groups) == 1 && out.groups[0].Title != noGroup)
	out.totals = [][2]string{
		{"Сотрудников", strconv.Itoa(len(list))}, {"Сдали", strconv.Itoa(passed)}, {"Не сдали", strconv.Itoa(failed)},
		{"Результат аннулирован", strconv.Itoa(annulled)}, {"Нет результата", strconv.Itoa(notFinished)},
	}
	out.dates = "—"
	if first != nil {
		a, b := first.In(loc).Format("02.01.2006"), last.In(loc).Format("02.01.2006")
		out.dates = a
		if a != b {
			out.dates = a + " — " + b
		}
	}
	if out.groups == nil {
		out.groups = []protocolGroup{}
	}
	return out
}

// jobText — должность и подразделение в одну ячейку.
func jobText(position, department *string) any {
	parts := nonEmpty(position, department)
	if len(parts) == 0 {
		return "—"
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return map[string]any{"t": parts[0], "sub": parts[1]}
}
