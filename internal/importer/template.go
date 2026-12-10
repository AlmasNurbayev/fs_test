package importer

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// Шаблон файла импорта (FR-IMP-2, разд. 5.5): лист «Вопросы» с примерами и лист «Инструкция».
// Лист «Инструкция» при импорте игнорируется (он второй, а читается «Вопросы»).

const instructionSheet = "Инструкция"

// IDWarning — предупреждение о колонке ID в шаблоне (заметка к ячейке и лист «Инструкция»).
const IDWarning = "Для новых вопросов колонку ID оставьте пустой: номер присвоит система. Заполняйте её только для обновления уже загруженных вопросов (режим «обновить существующие») и только их настоящими номерами из списка вопросов. Не нумеруйте строки: номер 1, 2, 3… совпадёт с чужими вопросами, и они будут перезаписаны."

// templateColumns — колонки листа «Вопросы» в порядке разд. 5.4; ID — последняя.
func templateColumns() []string {
	cols := []string{ColQuestion, ColQuestionKK, ColType}
	for n := 1; n <= MaxOptions; n++ {
		cols = append(cols, OptionColumn(n, false))
	}
	for n := 1; n <= MaxOptions; n++ {
		cols = append(cols, OptionColumn(n, true))
	}
	// ID — в самом конце, чтобы его не заполняли «по порядку» вместе с первыми колонками.
	return append(cols, ColCorrect, ColWeight, ColDifficulty, ColImage, ColExplanation, ColExplanationK, ColActive, ColID)
}

// templateExamples — примеры строк: один правильный ответ, несколько и два языка.
func templateExamples() []map[string]string {
	return []map[string]string{
		{
			ColQuestion: "Каким документом в ЗУП оформляется ежегодный отпуск?",
			ColType:     "один", OptionColumn(1, false): "Отпуск", OptionColumn(2, false): "Командировка",
			OptionColumn(3, false): "Больничный лист", ColCorrect: "1", ColWeight: "1", ColDifficulty: "1",
			ColExplanation: "Ежегодный отпуск оформляется документом «Отпуск».", ColActive: "да",
		},
		{
			ColQuestion: "Какие виды начислений входят в расчёт среднего заработка?",
			ColType:     "несколько", OptionColumn(1, false): "Оклад", OptionColumn(2, false): "Премия за месяц",
			OptionColumn(3, false): "Материальная помощь", OptionColumn(4, false): "Надбавка за вредность",
			ColCorrect: "1;2;4", ColWeight: "2", ColDifficulty: "2", ColActive: "да",
		},
		{
			ColQuestion: "Каким документом в ЗУП оформляется ежегодный отпуск?", ColQuestionKK: "ЗУП-та жыл сайынғы демалыс қандай құжатпен рәсімделеді?",
			OptionColumn(1, false): "Отпуск", OptionColumn(2, false): "Командировка", OptionColumn(3, false): "Больничный лист",
			OptionColumn(1, true): "Демалыс", OptionColumn(2, true): "Іссапар", OptionColumn(3, true): "Еңбекке жарамсыздық парағы",
			ColCorrect: "1", ColExplanationK: "Жыл сайынғы демалыс «Демалыс» құжатымен рәсімделеді.",
		},
	}
}

type instructionRow struct{ column, required, description, example string }

func instructionColumns() []instructionRow {
	return []instructionRow{
		{ColQuestion, "один из двух", "Текст вопроса на русском. Если пуст, обязателен «Вопрос (каз)».", "Каким документом в ЗУП оформляется отпуск?"},
		{ColQuestionKK, "один из двух", "Текст вопроса на казахском.", "ЗУП-та демалыс қандай құжатпен рәсімделеді?"},
		{ColType, "нет", "«один» или «несколько». Если пусто, тип определяется по числу правильных ответов.", "один"},
		{"Ответ 1 … Ответ 10", "если есть «Вопрос»", "Русские тексты вариантов, не меньше двух. Номера идут подряд, пропускать нельзя. Если «Вопрос» пуст, эти колонки пустые.", "Отпуск"},
		{"Ответ 1 (каз) … Ответ 10 (каз)", "если есть «Вопрос (каз)»", "Казахские тексты вариантов, не меньше двух; номер тот же, что у русского варианта. Если «Вопрос (каз)» пуст, эти колонки пустые.", "Демалыс"},
		{ColCorrect, "да", "Номера правильных вариантов через «;» или «,». Номер должен указывать на заполненный вариант.", "1 или 1;3"},
		{ColWeight, "нет", "Вес вопроса, по умолчанию 1. Дробная часть — через точку или запятую.", "2"},
		{ColDifficulty, "нет", "Сложность: 1, 2 или 3.", "2"},
		{ColImage, "нет", "Имя файла (или несколько через «;») из папки images/ ZIP-архива. Регистр букв не важен. В обычном .xlsx картинки не загружаются; исключение — имена из выгрузки (q<ID>_<номер>) в строке обновления: картинка остаётся прежней.", "otpusk.png"},
		{ColExplanation, "нет", "Показывается в разборе после тестирования.", "Отпуск оформляется документом «Отпуск»."},
		{ColExplanationK, "нет", "Пояснение на казахском; от русского не зависит.", ""},
		{ColActive, "нет", "«да» или «нет», по умолчанию «да». Неактивный вопрос в тестирования не выдаётся.", "да"},
		{ColID, "нет", "ТОЛЬКО ДЛЯ ОБНОВЛЕНИЯ. Номер вопроса в системе (колонка «№» в списке вопросов). Для новых вопросов оставьте пустым. Заполнено — в режиме «обновить существующие» содержимое этого вопроса будет заменено строкой файла (тема, владелец, ПО и версии не меняются), поэтому не нумеруйте строки сами. В режиме «добавить новые» строки с ID пропускаются, в режиме «обновить существующие» — строки без ID. Вопрос, который уже попадал в попытки, не обновляется.", "18342"},
	}
}

func instructionNotes() []string {
	return []string{
		"Как загружать",
		"1. Заполните лист «Вопросы»: одна строка — один вопрос. Строки-примеры удалите или замените своими.",
		"2. Чтобы добавить картинки, соберите ZIP-архив: файл .xlsx в корне и картинки в папке images/. Без картинок можно загружать один .xlsx.",
		"3. В форме загрузки выберите режим. Для новых вопросов («добавить новые») выберите правообладателя, тему, ПО и версии; для обновления («обновить существующие») ничего выбирать не нужно — вопросы находятся по ID. Перед сохранением откроется предпросмотр с ошибками по строкам и колонкам.",
		"",
		"Что задаётся в форме, а не в файле",
		"Владелец вопросов (клиент или библиотека организатора), тема, ПО и диапазон версий новых вопросов задаются в форме для всего файла. Колонок «Тема», «Клиент», «ПО», «Версия с», «Версия по» и «Авторские права» в файле нет: если новым вопросам нужны разные версии ПО или темы, загрузите их разными файлами. При обновлении по ID всё это остаётся как у вопросов.",
		"",
		"Языки вопроса",
		"Вопрос можно заполнить на русском, на казахском или на обоих языках. На каждом заполняемом языке нужны текст вопроса и все варианты ответа. Номера вариантов на двух языках совпадают. Пояснения на двух языках независимы и необязательны. Строка без единого языка — ошибка.",
		"",
		"Правила файла",
		"Первая строка листа — заголовки; колонки ищутся по названию, порядок и регистр не важны, лишние колонки не учитываются (будет предупреждение). Пробелы в начале и конце значений обрезаются, пустые строки пропускаются.",
		"Все ячейки листа «Вопросы» имеют текстовый формат: так «443» и «3.10» не превращаются в числа и даты. Если создаёте файл заново, задайте колонкам «ID» и «Ответ N» текстовый формат.",
		"Не больше 5000 вопросов за один импорт; .xlsx — до 20 МБ, .zip — до 200 МБ; у вопроса не больше 10 картинок и 10 вариантов ответа.",
		"Картинки, вставленные прямо в ячейки Excel, не поддерживаются.",
		"Этот лист при импорте игнорируется.",
	}
}

// Template собирает шаблон файла импорта.
func Template() ([]byte, error) {
	return workbook(templateExamples(), "Шаблон импорта вопросов", nil)
}

// workbook собирает книгу импорта: лист «Вопросы» со строками rows (значения по названиям
// колонок) и лист «Инструкция» с заголовком title и абзацами intro перед таблицей колонок.
func workbook(rows []map[string]string, title string, intro []string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheetName); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(instructionSheet); err != nil {
		return nil, err
	}
	if err := fillQuestions(f, rows); err != nil {
		return nil, err
	}
	if err := fillInstruction(f, title, intro); err != nil {
		return nil, err
	}
	idx, err := f.GetSheetIndex(sheetName)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(idx)
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fillQuestions(f *excelize.File, rows []map[string]string) error {
	cols := templateColumns()
	last, err := excelize.CoordinatesToCellName(len(cols), 1)
	if err != nil {
		return err
	}
	lastCol, _ := excelize.ColumnNumberToName(len(cols))

	// Текстовый формат всех ячеек: числа и версии не превращаются в числа и даты (решение 102).
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49, Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	if err != nil {
		return err
	}
	if err := f.SetColStyle(sheetName, "A:"+lastCol, text); err != nil {
		return err
	}
	head, err := f.NewStyle(&excelize.Style{
		NumFmt:    49,
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DDEBF7"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
		Border:    []excelize.Border{{Type: "bottom", Color: "808080", Style: 1}},
	})
	if err != nil {
		return err
	}
	for i, name := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellStr(sheetName, cell, name); err != nil {
			return err
		}
		width := 14.0
		switch {
		case name == ColQuestion || name == ColQuestionKK || name == ColExplanation || name == ColExplanationK:
			width = 40
		case len(name) > 6 && name[:6] == "Ответ ":
			width = 22
		}
		colName, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetColWidth(sheetName, colName, colName, width); err != nil {
			return err
		}
	}
	if err := f.SetCellStyle(sheetName, "A1", last, head); err != nil {
		return err
	}
	// ID — только для обновления: подставленные «для порядка» номера перезапишут чужие вопросы.
	warn, err := f.NewStyle(&excelize.Style{
		NumFmt:    49,
		Font:      &excelize.Font{Bold: true, Color: "C00000"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FDE9E7"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
		Border:    []excelize.Border{{Type: "bottom", Color: "808080", Style: 1}},
	})
	if err != nil {
		return err
	}
	idCell, _ := excelize.CoordinatesToCellName(indexOf(cols, ColID)+1, 1)
	if err := f.SetCellStyle(sheetName, idCell, idCell, warn); err != nil {
		return err
	}
	if err := f.AddComment(sheetName, excelize.Comment{
		Cell: idCell, Author: "Система", Width: 320, Height: 130,
		Paragraph: []excelize.RichTextRun{
			{Text: "ID вводить только для обновления.\n", Font: &excelize.Font{Bold: true, Color: "C00000"}},
			{Text: IDWarning},
		},
	}); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheetName, 1, 32); err != nil {
		return err
	}
	for r, example := range rows {
		for i, name := range cols {
			if v, ok := example[name]; ok {
				cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
				if err := f.SetCellStr(sheetName, cell, v); err != nil {
					return err
				}
			}
		}
	}
	if err := f.SetPanes(sheetName, &excelize.Panes{Freeze: true, Split: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	// Выпадающие списки подсказывают допустимые значения; сами значения проверяет импорт.
	for _, v := range []struct {
		column string
		list   []string
	}{{ColType, []string{"один", "несколько"}}, {ColDifficulty, []string{"1", "2", "3"}}, {ColActive, []string{"да", "нет"}}} {
		i := indexOf(cols, v.column)
		name, _ := excelize.ColumnNumberToName(i + 1)
		dv := excelize.NewDataValidation(true)
		dv.Sqref = fmt.Sprintf("%s2:%s%d", name, name, MaxQuestions+1)
		dv.AllowBlank = true
		if err := dv.SetDropList(v.list); err != nil {
			return err
		}
		if err := f.AddDataValidation(sheetName, dv); err != nil {
			return err
		}
	}
	return nil
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return -1
}

func fillInstruction(f *excelize.File, title string, intro []string) error {
	titleStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}})
	if err != nil {
		return err
	}
	wrap, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	if err != nil {
		return err
	}
	head, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DDEBF7"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return err
	}
	for col, w := range map[string]float64{"A": 30, "B": 22, "C": 90, "D": 36} {
		if err := f.SetColWidth(instructionSheet, col, col, w); err != nil {
			return err
		}
	}
	row := 1
	set := func(col string, v string) error {
		return f.SetCellStr(instructionSheet, fmt.Sprintf("%s%d", col, row), v)
	}
	if err := set("A", title); err != nil {
		return err
	}
	if err := f.SetCellStyle(instructionSheet, "A1", "A1", titleStyle); err != nil {
		return err
	}
	red, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "C00000"}})
	if err != nil {
		return err
	}
	row = 2
	if err := set("A", "Внимание! "+IDWarning); err != nil {
		return err
	}
	if err := f.SetCellStyle(instructionSheet, "A2", "A2", red); err != nil {
		return err
	}
	row = 3
	for _, line := range intro {
		cell := fmt.Sprintf("A%d", row)
		if err := set("A", line); err != nil {
			return err
		}
		if err := f.MergeCell(instructionSheet, cell, fmt.Sprintf("D%d", row)); err != nil {
			return err
		}
		if err := f.SetCellStyle(instructionSheet, cell, cell, wrap); err != nil {
			return err
		}
		if err := f.SetRowHeight(instructionSheet, row, rowHeight(line)); err != nil {
			return err
		}
		row++
	}
	if len(intro) > 0 {
		row++
	}
	headRow := row
	for i, h := range []string{"Колонка", "Обязательна", "Описание", "Пример"} {
		if err := f.SetCellStr(instructionSheet, fmt.Sprintf("%c%d", 'A'+i, headRow), h); err != nil {
			return err
		}
	}
	if err := f.SetCellStyle(instructionSheet, fmt.Sprintf("A%d", headRow), fmt.Sprintf("D%d", headRow), head); err != nil {
		return err
	}
	redWrap, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "C00000"},
		Alignment: &excelize.Alignment{Vertical: "top", WrapText: true},
	})
	if err != nil {
		return err
	}
	for _, c := range instructionColumns() {
		row++
		for i, v := range []string{c.column, c.required, c.description, c.example} {
			if err := f.SetCellStr(instructionSheet, fmt.Sprintf("%c%d", 'A'+i, row), v); err != nil {
				return err
			}
		}
		style := wrap
		if c.column == ColID {
			style = redWrap
		}
		if err := f.SetCellStyle(instructionSheet, fmt.Sprintf("A%d", row), fmt.Sprintf("D%d", row), style); err != nil {
			return err
		}
	}
	row += 2
	for _, line := range instructionNotes() {
		if line == "" {
			row++
			continue
		}
		if err := set("A", line); err != nil {
			return err
		}
		// Заголовки разделов — короткие строки без точки в конце; абзацы объединяются по ширине таблицы.
		if len([]rune(line)) < 40 && line[len(line)-1] != '.' {
			if err := f.SetCellStyle(instructionSheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), titleStyle); err != nil {
				return err
			}
		} else {
			cell := fmt.Sprintf("A%d", row)
			if err := f.MergeCell(instructionSheet, cell, fmt.Sprintf("D%d", row)); err != nil {
				return err
			}
			if err := f.SetCellStyle(instructionSheet, cell, cell, wrap); err != nil {
				return err
			}
			if err := f.SetRowHeight(instructionSheet, row, rowHeight(line)); err != nil {
				return err
			}
		}
		row++
	}
	return nil
}

// rowHeight — высота строки с переносом: ширина объединённых колонок около 180 знаков.
func rowHeight(s string) float64 {
	lines := len([]rune(s))/150 + 1
	return float64(lines) * 16
}
