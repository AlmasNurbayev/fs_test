package service

import (
	"github.com/AlmasNurbayev/fs_test/internal/importer"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Правила содержимого строки импорта (FR-IMP-4): те же, что у формы вопроса, — их проверяет
// normalizeQuestion, а здесь ошибки получают номер строки и колонку файла. Без HTTP и базы.

// importContent — содержимое вопроса из строки файла. ПО и версии добавляет вызывающий
// (они задаются формой и справочником), картинки — тоже.
func importContent(r importer.Row) repo.QuestionContent {
	c := repo.QuestionContent{
		Type:          r.Type,
		Text:          r.Text,
		TextKK:        r.TextKK,
		Weight:        r.Weight,
		Difficulty:    r.Difficulty,
		Explanation:   r.Explanation,
		ExplanationKK: r.ExplanationKK,
	}
	if c.Type == "" {
		c.Type = QuestionSingle
	}
	for _, o := range r.Options {
		c.Options = append(c.Options, repo.Option{Text: o.Text, TextKK: o.TextKK, IsCorrect: o.Correct})
	}
	return c
}

// CheckImportRow проверяет содержимое строки и возвращает ошибки с колонками файла. Ошибки
// разбора (пропуск варианта, номер правильного вне диапазона) сюда не дублируются: если у
// строки они есть, её варианты не проверяются повторно (reported).
func CheckImportRow(r importer.Row, reported []importer.Problem) []importer.Problem {
	skipOptions := false
	for _, p := range reported {
		if p.Row == r.Line && !p.Warning && (p.Code == importer.ProblemOptionGap || p.Code == importer.ProblemCorrectRange) {
			skipOptions = true
		}
	}
	c := importContent(r)
	errs := normalizeQuestion(&c)

	var out []importer.Problem
	add := func(col, code string) {
		out = append(out, importer.Problem{Row: r.Line, Column: col, Code: code})
	}
	for field, code := range errs {
		switch field {
		case "text":
			add(importer.ColQuestion, code)
		case "text_kk":
			add(importer.ColQuestionKK, code)
		case "explanation":
			add(importer.ColExplanation, code)
		case "explanation_kk":
			add(importer.ColExplanationK, code)
		case "weight":
			add(importer.ColWeight, code)
		case "difficulty":
			add(importer.ColDifficulty, code)
		case "options":
			if !skipOptions {
				add(optionColumn(r, code), code)
			}
		}
	}
	sortProblems(out)
	return out
}

// optionColumn — колонка, на которую указывает ошибка вариантов.
func optionColumn(r importer.Row, code string) string {
	switch code {
	case "no_correct", "single_correct":
		return importer.ColCorrect
	case "options_ru":
		for i, o := range r.Options {
			if o.Text == nil {
				return importer.OptionColumn(i+1, false)
			}
		}
	case "options_kk":
		for i, o := range r.Options {
			if o.TextKK == nil {
				return importer.OptionColumn(i+1, true)
			}
		}
	case "too_long":
		for i, o := range r.Options {
			if o.Text != nil && len([]rune(*o.Text)) > maxOptionText {
				return importer.OptionColumn(i+1, false)
			}
			if o.TextKK != nil && len([]rune(*o.TextKK)) > maxOptionText {
				return importer.OptionColumn(i+1, true)
			}
		}
	}
	return importer.OptionColumn(1, false)
}

// sortProblems — порядок стабильный: map даёт ошибки в случайном, а предпросмотр и тесты
// ждут одного и того же.
func sortProblems(p []importer.Problem) {
	for i := 1; i < len(p); i++ {
		for j := i; j > 0 && p[j].Column < p[j-1].Column; j-- {
			p[j], p[j-1] = p[j-1], p[j]
		}
	}
}
