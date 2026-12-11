package service

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// Шапка выгрузки не зависит от ширины первых колонок таблицы: в детализации попытки первая
// колонка — «№» шириной 5, и подписи шапки в ней ломались по буквам.
func TestXLSXHeading(t *testing.T) {
	stamp := ExportStamp{Login: "admin", At: time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC), Text: "11.12.2026 09:00 (Asia/Almaty)"}
	meta := make([][2]string, 10)
	for i := range meta {
		meta[i] = [2]string{"Должность и подразделение на момент попытки", "Значение"}
	}
	doc, err := newXLSX("Попытка", "Попытка № 1", stamp, time.UTC, meta, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.table([]string{"№", "Состояние", "Вопрос", "Баллы"}, []float64{5, 12, 50, 8}); err != nil {
		t.Fatal(err)
	}
	if err := doc.add([]any{1, "Отвечен", "Текст", 1}, false); err != nil {
		t.Fatal(err)
	}
	data, err := doc.bytes()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	merged, err := f.GetMergeCells("Попытка")
	if err != nil {
		t.Fatal(err)
	}
	// Подпись — A:C (5 + 12 + 50 ≥ 30 символов), значение — в D, по строке на параметр.
	labels := 0
	for _, m := range merged {
		if m.GetStartAxis()[0] == 'A' && m.GetEndAxis()[0] == 'C' {
			labels++
		}
	}
	if labels != len(meta) {
		t.Errorf("подписи шапки не объединены: %v", merged)
	}
	if v, _ := f.GetCellValue("Попытка", "D2"); v != "Значение" {
		t.Errorf("значение шапки: %q", v)
	}
	// Над таблицей 12 строк — шапка не закрепляется, строка заголовков повторяется при печати.
	panes, err := f.GetPanes("Попытка")
	if err != nil || panes.Freeze {
		t.Errorf("закреплена высокая шапка: %+v, %v", panes, err)
	}
	var printTitles string
	for _, n := range f.GetDefinedName() {
		if n.Name == "_xlnm.Print_Titles" && n.Scope == "Попытка" {
			printTitles = n.RefersTo
		}
	}
	if printTitles != "'Попытка'!$13:$13" {
		t.Errorf("строка заголовков для печати: %q", printTitles)
	}

	// Короткая шапка — заголовки таблицы закреплены.
	doc, _ = newXLSX("Лист", "Отчёт", stamp, time.UTC, [][2]string{{"Клиент", "ТОО"}}, "")
	if err := doc.table([]string{"Тестирование", "Назначено"}, []float64{36, 11}); err != nil {
		t.Fatal(err)
	}
	data, _ = doc.bytes()
	f2, _ := excelize.OpenReader(bytes.NewReader(data))
	defer func() { _ = f2.Close() }()
	if panes, _ := f2.GetPanes("Лист"); !panes.Freeze || panes.YSplit != 4 {
		t.Errorf("заголовки не закреплены: %+v", panes)
	}
}
