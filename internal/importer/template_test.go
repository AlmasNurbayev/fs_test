package importer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// FR-IMP-2: шаблон открывается и читается тем же разбором, что и загруженный файл, а примеры
// в нём не содержат ошибок. Лист «Инструкция» при импорте игнорируется.
func TestTemplateParses(t *testing.T) {
	data, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	src, err := Open(data)
	if err != nil || src.Archive {
		t.Fatalf("%v", err)
	}
	p, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != len(templateExamples()) || len(p.Problems) != 0 {
		t.Fatalf("строк %d, проблемы %v", len(p.Rows), p.Problems)
	}
	if r := p.Rows[0]; r.Type != "single" || len(r.Options) != 3 {
		t.Errorf("пример 1: %+v", r)
	}
	if r := p.Rows[1]; r.Type != "multi" || countCorrect(r.Options) != 3 {
		t.Errorf("пример 2: %+v", r)
	}
	if r := p.Rows[2]; r.Text == nil || r.TextKK == nil || r.Options[0].TextKK == nil || r.ExplanationKK == nil {
		t.Errorf("пример 3: %+v", r)
	}
}

// Колонки шаблона — ровно те, что разбор знает.
func TestTemplateColumnsKnown(t *testing.T) {
	data, _ := Template()
	src, _ := Open(data)
	p, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, pr := range p.Problems {
		if pr.Code == ProblemUnknownColumn {
			t.Errorf("шаблон содержит нераспознанную колонку %q", pr.Column)
		}
	}
	if got := len(templateColumns()); got != 4+MaxOptions*2+7 {
		t.Errorf("колонок %d", got)
	}
}

// ID — только для обновления: предупреждение стоит в заметке к заголовку и на листе «Инструкция».
func TestTemplateWarnsAboutID(t *testing.T) {
	data, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	comments, err := f.GetComments(sheetName)
	lastCell, _ := excelize.CoordinatesToCellName(len(templateColumns()), 1) // ID — последняя колонка
	var text strings.Builder
	for _, c := range comments {
		text.WriteString(c.Text)
		for _, p := range c.Paragraph {
			text.WriteString(p.Text)
		}
	}
	if err != nil || len(comments) != 1 || comments[0].Cell != lastCell || !strings.Contains(text.String(), "только для обновления") {
		t.Errorf("заметка к ID: %+v, %v", comments, err)
	}
	if v, _ := f.GetCellValue(instructionSheet, "A2"); !strings.Contains(v, "ID") || !strings.Contains(v, "перезаписаны") {
		t.Errorf("предупреждение на листе инструкции: %q", v)
	}
}
