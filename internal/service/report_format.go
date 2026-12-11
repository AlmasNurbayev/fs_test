package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Тексты выгрузок — на русском (FR-LANG-9), как в админке.

// fmtNum — число из сотых долей без лишних нулей, с запятой: 3, 3,5, 58,33.
func fmtNum(h int64) string {
	sign := ""
	if h < 0 {
		sign, h = "-", -h
	}
	whole, frac := h/100, h%100
	if frac == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	f := fmt.Sprintf("%02d", frac)
	return sign + strconv.FormatInt(whole, 10) + "," + strings.TrimSuffix(f, "0")
}

// num — число из сотых долей для ячейки XLSX; nil — пустая ячейка.
func num(h *int64) any {
	if h == nil {
		return nil
	}
	return float64(*h) / 100
}

// scoreText — «3 из 6 (50 %)», как на экране.
func scoreText(score, max, percent *int64) string {
	if score == nil || max == nil || percent == nil {
		return "—"
	}
	return fmtNum(*score) + " из " + fmtNum(*max) + " (" + fmtNum(*percent) + " %)"
}

// durationText — «1 ч 05 мин», «4 мин 07 с», «35 с».
func durationText(sec int) string {
	h, m, s := sec/3600, sec%3600/60, sec%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d ч %02d мин", h, m)
	case m > 0:
		return fmt.Sprintf("%d мин %02d с", m, s)
	}
	return fmt.Sprintf("%d с", s)
}

// spent — затраченное время завершённой попытки.
func spent(started time.Time, finished *time.Time) string {
	if finished == nil {
		return "—"
	}
	return durationText(int(finished.Sub(started) / time.Second))
}

// dt — дата и время в поясе документа.
func dt(t time.Time, loc *time.Location) string { return t.In(loc).Format("02.01.2006 15:04") }

// optDT — то же для необязательного времени.
func optDT(t *time.Time, loc *time.Location) string {
	if t == nil {
		return "—"
	}
	return dt(*t, loc)
}

// nameOf — название тестирования на любом из языков (FR-LANG-5).
func nameOf(ru, kk *string) string {
	if ru != nil && *ru != "" {
		return *ru
	}
	if kk != nil {
		return *kk
	}
	return ""
}

func orDash(s *string) string {
	if s == nil || *s == "" {
		return "—"
	}
	return *s
}

var (
	//nolint:gosec // G101: подписи статусов («passed»), а не учётные данные
	assignmentStatusText = map[string]string{
		"not_started": "Не начат", "in_progress": "В процессе", "passed": "Пройден", "failed": "Не пройден",
		"annulled": "Результат аннулирован", "expired": "Просрочен", "revoked": "Отозван",
	}
	finishReasonText   = map[string]string{"user": "тестируемый завершил сам", "timeout": "завершена по истечении времени", "admin": "завершена отзывом назначения"}
	questionStatusText = map[string]string{
		"not_issued": "Не выдан", "issued": "Без ответа", "answered": "Отвечен", "skipped": "Пропущен",
	}
	langText = map[string]string{"ru": "русский", "kk": "казахский"}
)

// verdictText — «Сдал», «Не сдал», «Идёт».
func verdictText(status string, passed *bool) string {
	switch {
	case status == AttemptInProgress:
		return "Идёт"
	case passed != nil && *passed:
		return "Сдал"
	}
	return "Не сдал"
}

// annulText — «Аннулирован 10.12.2026 15:04. Аннулировал: Иванов. Причина: …» (FR-RE-1).
func annulText(at *time.Time, by, reason *string, loc *time.Location) string {
	if at == nil {
		return ""
	}
	return "Аннулирован " + dt(*at, loc) + ". Аннулировал: " + orDash(by) + ". Причина: " + orDash(reason)
}

// tone — ячейка PDF с оформлением (lib.typ, cell).
func tone(text, t string) map[string]string { return map[string]string{"t": text, "tone": t} }

// verdictCell — итог попытки в PDF: аннулирование — красной меткой, иначе вердикт цветом.
func verdictCell(a repo.AttemptRow, loc *time.Location) any {
	if text := annulText(a.AnnulledAt, a.AnnulledByName, a.AnnulReason, loc); text != "" {
		return tone(text, "annulled")
	}
	v := verdictText(a.Status, a.Passed)
	switch v {
	case "Сдал":
		return tone(v, "ok")
	case "Не сдал":
		return tone(v, "bad")
	}
	return v
}

// fileName — имя файла выгрузки без символов, запрещённых в файловых системах.
func fileName(base, ext string) string {
	base = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return ' '
		}
		return r
	}, base)
	base = strings.Join(strings.Fields(base), " ")
	if r := []rune(base); len(r) > 120 {
		base = string(r[:120])
	}
	return base + "." + ext
}
