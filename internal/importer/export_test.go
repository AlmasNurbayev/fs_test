package importer

import (
	"bytes"
	"reflect"
	"testing"
)

func sp(s string) *string { return &s }

// FR-IMP-9: выгрузка читается импортом обратно без потерь и без проблем.
func TestExportRoundTrip(t *testing.T) {
	id1, id2 := int64(18342), int64(7)
	two := 2
	rows := []Row{
		{ID: &id1, Text: sp("Каким документом оформляется отпуск?"), Type: "single", Weight: 1.5, Difficulty: &two,
			Options:     []Option{{Text: sp("Отпуск"), Correct: true}, {Text: sp("Командировка")}, {Text: sp("443")}},
			Explanation: sp("Документ «Отпуск»."), Active: true, Images: []string{"q18342_1.png"}},
		{ID: &id2, Text: sp("Что входит в средний заработок?"), TextKK: sp("Орташа жалақыға не кіреді?"), Type: "multi", Weight: 1,
			Options: []Option{
				{Text: sp("Оклад"), TextKK: sp("Жалақы"), Correct: true},
				{Text: sp("Премия"), TextKK: sp("Сыйлықақы"), Correct: true},
				{Text: sp("3.10"), TextKK: sp("3.10")},
			},
			ExplanationKK: sp("Түсініктеме"), Active: false},
	}
	book, err := ExportBook(rows, "Отпуска")
	if err != nil {
		t.Fatal(err)
	}
	var zipBuf bytes.Buffer
	png := []byte("\x89PNG\r\n\x1a\nкартинка")
	if err := WriteExportZip(&zipBuf, "Отпуска.xlsx", book, []ExportImage{{Name: "q18342_1.png", Open: func() ([]byte, error) { return png, nil }}}); err != nil {
		t.Fatal(err)
	}
	src, err := Open(zipBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !src.HasImage("q18342_1.png") {
		t.Fatalf("в архиве нет картинки: %v", src.ImageNames())
	}
	if got, err := src.Image("q18342_1.png"); err != nil || !bytes.Equal(got, png) {
		t.Fatalf("картинка: %v", err)
	}
	parsed, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Problems) != 0 {
		t.Fatalf("проблемы разбора выгрузки: %+v", parsed.Problems)
	}
	if len(parsed.Rows) != len(rows) {
		t.Fatalf("строк %d", len(parsed.Rows))
	}
	for i := range rows {
		want := rows[i]
		want.Line = i + 2
		if !reflect.DeepEqual(parsed.Rows[i], want) {
			t.Errorf("строка %d:\n got %+v\nwant %+v", i+2, parsed.Rows[i], want)
		}
	}
}
