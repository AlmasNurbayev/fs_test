package importer

import "testing"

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
	if r := p.Rows[0]; r.Type != "single" || len(r.Options) != 3 || *r.VersionFrom != (Version{3, 1, 0}) {
		t.Errorf("пример 1: %+v", r)
	}
	if r := p.Rows[1]; r.Type != "multi" || countCorrect(r.Options) != 3 || *r.VersionTo != (Version{3, 1, 25}) {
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
	if got := len(templateColumns()); got != 6+MaxOptions*2+7 {
		t.Errorf("колонок %d", got)
	}
}
