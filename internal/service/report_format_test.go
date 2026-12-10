package service

import "testing"

func TestReportFormat(t *testing.T) {
	h := func(v int64) *int64 { return &v }
	for in, want := range map[int64]string{300: "3", 350: "3,5", 5833: "58,33", 5: "0,05", -250: "-2,5"} {
		if got := fmtNum(in); got != want {
			t.Errorf("fmtNum(%d) = %q, want %q", in, got, want)
		}
	}
	if got := scoreText(h(300), h(600), h(5000)); got != "3 из 6 (50 %)" {
		t.Errorf("scoreText = %q", got)
	}
	if scoreText(nil, h(600), h(0)) != "—" {
		t.Error("scoreText без баллов")
	}
	for sec, want := range map[int]string{35: "35 с", 247: "4 мин 07 с", 3900: "1 ч 05 мин"} {
		if got := durationText(sec); got != want {
			t.Errorf("durationText(%d) = %q, want %q", sec, got, want)
		}
	}
	if got := fileName(`Отчёт: "А/Б"  тест`, "pdf"); got != "Отчёт А Б тест.pdf" {
		t.Errorf("fileName = %q", got)
	}
	ru, kk := "Рус", "Қаз"
	if s, fb := inLang(&ru, &kk, "kk"); s != kk || fb {
		t.Errorf("inLang kk = %q %v", s, fb)
	}
	if s, fb := inLang(&ru, nil, "kk"); s != ru || !fb {
		t.Errorf("inLang fallback = %q %v", s, fb)
	}
}
