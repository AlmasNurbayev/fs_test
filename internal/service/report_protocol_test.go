package service

import (
	"testing"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// FR-RE-5, решение 129: строки протокола по учебным группам, лучший результат, итоги.
func TestProtocolBody(t *testing.T) {
	str := func(s string) *string { return &s }
	at := time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC)
	row := func(name string, group *string, best *repo.AttemptBrief, annulled int, status string) repo.ReportRow {
		r := repo.ReportRow{Best: best, Annulled: annulled}
		r.FullName, r.Login, r.TrainingGroup, r.Status = name, "l", group, status
		r.Position, r.Department = str("Кассир"), str("Касса")
		return r
	}
	list := []repo.ReportRow{
		row("Яковлев", nil, nil, 0, "not_started"),
		row("Борисов", str("Группа 2"), &repo.AttemptBrief{Score: 300, MaxScore: 400, Percent: 7500, Passed: true, FinishedAt: at,
			Position: str("Бухгалтер"), Department: str("Расчёт")}, 1, "passed"),
		row("Алиев", str("Группа 2"), nil, 2, "annulled"),
		row("Петров", str("Группа 1"), &repo.AttemptBrief{Score: 100, MaxScore: 400, Percent: 2500, FinishedAt: at.Add(48 * time.Hour)}, 0, "failed"),
	}
	b := protocolBody(list, time.UTC)
	if !b.grouped || len(b.groups) != 3 {
		t.Fatalf("группы: %+v", b.groups)
	}
	titles := []string{b.groups[0].Title, b.groups[1].Title, b.groups[2].Title}
	if titles[0] != "Учебная группа: Группа 1" || titles[1] != "Учебная группа: Группа 2" || titles[2] != noGroup {
		t.Errorf("порядок групп: %q", titles)
	}
	g2 := b.groups[1]
	if g2.Rows[0][0] != "2" || g2.Rows[0][1].(map[string]any)["t"] != "Алиев" || len(g2.Annulled) != 1 || g2.Annulled[0] != 0 {
		t.Errorf("группа 2: %+v", g2)
	}
	best := g2.Rows[1]
	if job := best[2].(map[string]any); job["t"] != "Бухгалтер" || job["sub"] != "Расчёт" {
		t.Errorf("должность на момент попытки: %v", best[2])
	}
	if best[3] != "10.12.2026" || best[4] != "3 из 4" || best[5] != "75" || best[6].(map[string]any)["t"] != "Сдал" {
		t.Errorf("лучший результат: %v", best)
	}
	if b.dates != "10.12.2026 — 12.12.2026" {
		t.Errorf("даты: %q", b.dates)
	}
	want := [][2]string{{"Сотрудников", "4"}, {"Сдали", "1"}, {"Не сдали", "1"}, {"Результат аннулирован", "1"}, {"Нет результата", "1"}}
	for i, w := range want {
		if b.totals[i] != w {
			t.Errorf("итоги: %v", b.totals)
		}
	}

	// Без учебных групп — без заголовков; пустой отбор — пустой список.
	if b := protocolBody([]repo.ReportRow{row("Яковлев", nil, nil, 0, "not_started")}, time.UTC); b.grouped || b.dates != "—" {
		t.Errorf("без групп: %+v", b)
	}
	if b := protocolBody(nil, time.UTC); len(b.groups) != 0 || b.groups == nil {
		t.Errorf("пусто: %+v", b.groups)
	}
	if passText("points", 12.5) != "12,5 баллов" || passText("percent", 70) != "70 %" {
		t.Error("проходной порог")
	}
}
