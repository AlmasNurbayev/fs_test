package importer

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Названия колонок листа «Вопросы» (разд. 5.4 требований).
const (
	ColID           = "ID"
	ColVersionFrom  = "Версия с"
	ColVersionTo    = "Версия по"
	ColQuestion     = "Вопрос"
	ColQuestionKK   = "Вопрос (каз)"
	ColType         = "Тип"
	ColCorrect      = "Правильные"
	ColWeight       = "Баллы"
	ColDifficulty   = "Сложность"
	ColImage        = "Картинка"
	ColExplanation  = "Пояснение"
	ColExplanationK = "Пояснение (каз)"
	ColActive       = "Активен"

	sheetName  = "Вопросы"
	MaxOptions = 10
)

// OptionColumn возвращает название колонки варианта: «Ответ 3» или «Ответ 3 (каз)».
func OptionColumn(n int, kk bool) string {
	if kk {
		return fmt.Sprintf("Ответ %d (каз)", n)
	}
	return fmt.Sprintf("Ответ %d", n)
}

// Коды проблем строки. Серьёзность — в Problem.Warning.
const (
	ProblemInvalidNumber  = "invalid_number"  // ID, баллы, сложность не число
	ProblemInvalidVersion = "invalid_version" // не «мажор.минор[.релиз]»
	ProblemInvalidType    = "invalid_type"
	ProblemInvalidActive  = "invalid_active"
	ProblemInvalidCorrect = "invalid_correct" // в «Правильные» не номера
	ProblemCorrectRange   = "correct_range"   // номер без варианта (FR-IMP-4)
	ProblemCorrectRepeat  = "correct_repeat"
	ProblemOptionGap      = "option_gap" // пропущен номер между вариантами
	ProblemImageMissing   = "image_missing"
	ProblemImageRepeat    = "image_repeat"
	ProblemImagesCount    = "images_count"
	ProblemImagesNoZip    = "images_no_archive" // картинки названы, а архива нет
	ProblemIDRepeat       = "id_repeat"
	ProblemUnknownColumn  = "unknown_column" // предупреждение: колонка не распознана
)

// Problem — ошибка или предупреждение по строке файла (FR-IMP-3, FR-IMP-4). Row — номер
// строки в Excel, Column — название колонки; для проблем всего файла Row равна 0.
type Problem struct {
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Code    string `json:"code"`
	Value   string `json:"value,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

// Version — версия ПО из колонок «Версия с» и «Версия по».
type Version struct {
	Major, Minor, Release int
}

// Option — вариант ответа строки. Номер в списке — номер варианта (1…).
type Option struct {
	Text, TextKK *string
	Correct      bool
}

// Row — один вопрос файла. Значения «из формы» (пустые версии) остаются nil.
type Row struct {
	Line          int // номер строки в Excel
	ID            *int64
	VersionFrom   *Version
	VersionTo     *Version
	Text, TextKK  *string
	Type          string // "single" или "multi"; пусто в файле — по числу правильных (FR-IMP-10)
	Options       []Option
	Weight        float64
	Difficulty    *int
	Images        []string // имена как в таблице
	Explanation   *string
	ExplanationKK *string
	Active        bool
}

// Parsed — результат разбора: строки, которые удалось прочитать, и проблемы по ним. Строка
// с проблемой-ошибкой остаётся в Rows: предпросмотр показывает её и даёт исключить (FR-IMP-6).
type Parsed struct {
	Rows     []Row
	Problems []Problem
}

// Errors — проблемы-ошибки (без предупреждений) конкретной строки.
func (p *Parsed) Errors(line int) []Problem {
	var out []Problem
	for _, pr := range p.Problems {
		if pr.Row == line && !pr.Warning {
			out = append(out, pr)
		}
	}
	return out
}

var versionRe = regexp.MustCompile(`^(\d{1,4})\.(\d{1,4})(?:\.(\d{1,4}))?$`)

// Parse читает лист «Вопросы» (или единственный лист книги): первая строка — заголовки,
// колонки ищутся по названию без учёта регистра, пробелов и порядка (разд. 5.4).
func Parse(s *Source) (*Parsed, error) {
	f, err := excelize.OpenReader(bytes.NewReader(s.xlsx), excelize.Options{
		// Сырые значения: «443» остаётся «443», дата не превращается в число, а число — в дату.
		RawCellValue:      true,
		UnzipSizeLimit:    MaxUnpackedBytes,
		UnzipXMLSizeLimit: 64 << 20,
	})
	if err != nil {
		return nil, fileErr(CodeXLSXInvalid, "%v", err)
	}
	defer f.Close()

	sheet, err := pickSheet(f)
	if err != nil {
		return nil, err
	}
	it, err := f.Rows(sheet)
	if err != nil {
		return nil, fileErr(CodeXLSXInvalid, "%v", err)
	}
	defer it.Close()

	p := &Parsed{}
	var cols columns
	line := 0
	for it.Next() {
		line++
		cells, err := it.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fileErr(CodeXLSXInvalid, "строка %d: %v", line, err)
		}
		if line == 1 {
			if cols, err = readHeader(cells, p); err != nil {
				return nil, err
			}
			continue
		}
		if blank(cells) {
			continue
		}
		if len(p.Rows) >= MaxQuestions {
			return nil, fileErr(CodeTooManyRows, "больше %d вопросов", MaxQuestions)
		}
		p.Rows = append(p.Rows, cols.row(line, cells, s, p))
	}
	if err := it.Error(); err != nil {
		return nil, fileErr(CodeXLSXInvalid, "%v", err)
	}
	if line == 0 {
		return nil, fileErr(CodeNoHeader, "")
	}
	if len(p.Rows) == 0 {
		return nil, fileErr(CodeNoRows, "")
	}
	checkRepeatedIDs(p)
	return p, nil
}

func pickSheet(f *excelize.File) (string, error) {
	list := f.GetSheetList()
	for _, name := range list {
		if strings.EqualFold(strings.TrimSpace(name), sheetName) {
			return name, nil
		}
	}
	// Лист «Инструкция» из шаблона при импорте игнорируется; без листа «Вопросы» годится только
	// книга из одного листа.
	if len(list) == 1 {
		return list[0], nil
	}
	return "", fileErr(CodeSheetNotFound, "листы: %s", strings.Join(list, ", "))
}

func blank(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// columns — номера колонок (с нуля) по названию.
type columns struct {
	byName map[string]int
	opts   [MaxOptions][2]int // [номер-1][0 — рус, 1 — каз]; -1 — колонки нет
}

func normHeader(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

func readHeader(cells []string, p *Parsed) (columns, error) {
	known := map[string]string{}
	for _, c := range []string{ColID, ColVersionFrom, ColVersionTo, ColQuestion, ColQuestionKK, ColType, ColCorrect,
		ColWeight, ColDifficulty, ColImage, ColExplanation, ColExplanationK, ColActive} {
		known[normHeader(c)] = c
	}
	for n := 1; n <= MaxOptions; n++ {
		known[normHeader(OptionColumn(n, false))] = OptionColumn(n, false)
		known[normHeader(OptionColumn(n, true))] = OptionColumn(n, true)
	}
	c := columns{byName: map[string]int{}}
	for i := range c.opts {
		c.opts[i] = [2]int{-1, -1}
	}
	for i, h := range cells {
		if strings.TrimSpace(h) == "" {
			continue
		}
		name, ok := known[normHeader(h)]
		if !ok {
			// Опечатка в названии не должна молча терять данные.
			p.Problems = append(p.Problems, Problem{Row: 1, Column: strings.TrimSpace(h), Code: ProblemUnknownColumn, Warning: true})
			continue
		}
		if _, dup := c.byName[name]; dup {
			return c, fileErr(CodeDuplicateCol, "%q", name)
		}
		c.byName[name] = i
	}
	for n := 1; n <= MaxOptions; n++ {
		for k, kk := range []bool{false, true} {
			if i, ok := c.byName[OptionColumn(n, kk)]; ok {
				c.opts[n-1][k] = i
			}
		}
	}
	if _, ok := c.byName[ColCorrect]; !ok {
		return c, fileErr(CodeMissingColumn, "%s", ColCorrect)
	}
	_, ru := c.byName[ColQuestion]
	_, kk := c.byName[ColQuestionKK]
	if !ru && !kk {
		return c, fileErr(CodeMissingColumn, "%s или %s", ColQuestion, ColQuestionKK)
	}
	return c, nil
}

// cell — значение колонки с обрезанными пробелами; пусто, если колонки нет.
func (c columns) cell(cells []string, name string) string {
	i, ok := c.byName[name]
	if !ok || i >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[i])
}

func (c columns) optionCell(cells []string, n int, kk bool) string {
	k := 0
	if kk {
		k = 1
	}
	i := c.opts[n-1][k]
	if i < 0 || i >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[i])
}

func textPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// row разбирает синтаксис ячеек строки. Правила содержимого вопроса (длины, число вариантов,
// языки, вес) проверяет сервис по тем же правилам, что и форма вопроса.
func (c columns) row(line int, cells []string, s *Source, p *Parsed) Row {
	bad := func(col, code, value string) {
		p.Problems = append(p.Problems, Problem{Row: line, Column: col, Code: code, Value: value})
	}
	r := Row{
		Line:          line,
		Text:          textPtr(c.cell(cells, ColQuestion)),
		TextKK:        textPtr(c.cell(cells, ColQuestionKK)),
		Explanation:   textPtr(c.cell(cells, ColExplanation)),
		ExplanationKK: textPtr(c.cell(cells, ColExplanationK)),
		Weight:        1,
		Active:        true,
	}

	if v := c.cell(cells, ColID); v != "" {
		if n, ok := wholeNumber(v); ok && n > 0 {
			id := n
			r.ID = &id
		} else {
			bad(ColID, ProblemInvalidNumber, v)
		}
	}
	for _, col := range []struct {
		name string
		dst  **Version
	}{{ColVersionFrom, &r.VersionFrom}, {ColVersionTo, &r.VersionTo}} {
		if v := c.cell(cells, col.name); v != "" {
			if ver, ok := parseVersion(v); ok {
				*col.dst = &ver
			} else {
				bad(col.name, ProblemInvalidVersion, v)
			}
		}
	}
	if v := c.cell(cells, ColWeight); v != "" {
		if w, ok := decimal(v); ok {
			r.Weight = w
		} else {
			bad(ColWeight, ProblemInvalidNumber, v)
		}
	}
	if v := c.cell(cells, ColDifficulty); v != "" {
		if n, ok := wholeNumber(v); ok {
			d := int(n)
			r.Difficulty = &d
		} else {
			bad(ColDifficulty, ProblemInvalidNumber, v)
		}
	}
	if v := c.cell(cells, ColActive); v != "" {
		if on, ok := parseYesNo(v); ok {
			r.Active = on
		} else {
			bad(ColActive, ProblemInvalidActive, v)
		}
	}

	r.Options = c.options(cells, line, p)
	typ := ""
	if v := c.cell(cells, ColType); v != "" {
		var ok bool
		if typ, ok = parseType(v); !ok {
			bad(ColType, ProblemInvalidType, v)
		}
	}
	r.Type = typ
	c.markCorrect(cells, &r, p)
	if r.Type == "" { // FR-IMP-10: тип не указан — по числу правильных
		r.Type = "single"
		if countCorrect(r.Options) > 1 {
			r.Type = "multi"
		}
	}
	c.images(cells, &r, s, p)
	return r
}

// options собирает варианты от первого до последнего заполненного номера. Номер без текста
// на обоих языках посередине — пропуск: он сдвинул бы номера в «Правильные».
func (c columns) options(cells []string, line int, p *Parsed) []Option {
	last := 0
	for n := 1; n <= MaxOptions; n++ {
		if c.optionCell(cells, n, false) != "" || c.optionCell(cells, n, true) != "" {
			last = n
		}
	}
	out := make([]Option, 0, last)
	for n := 1; n <= last; n++ {
		o := Option{Text: textPtr(c.optionCell(cells, n, false)), TextKK: textPtr(c.optionCell(cells, n, true))}
		if o.Text == nil && o.TextKK == nil {
			p.Problems = append(p.Problems, Problem{Row: line, Column: OptionColumn(n, false), Code: ProblemOptionGap})
		}
		out = append(out, o)
	}
	return out
}

// markCorrect читает «Правильные»: номера через «;» или «,». Номер должен указывать на
// вариант с текстом (FR-IMP-4).
func (c columns) markCorrect(cells []string, r *Row, p *Parsed) {
	v := c.cell(cells, ColCorrect)
	bad := func(code, value string) {
		p.Problems = append(p.Problems, Problem{Row: r.Line, Column: ColCorrect, Code: code, Value: value})
	}
	if v == "" {
		// Пустое «Правильные» ловит сервис как «нет правильного ответа».
		return
	}
	seen := map[int]bool{}
	for part := range strings.FieldsFuncSeq(v, func(r rune) bool { return r == ';' || r == ',' || r == ' ' || r == '\n' }) {
		n, ok := wholeNumber(part)
		if !ok || n < 1 {
			bad(ProblemInvalidCorrect, part)
			continue
		}
		i := int(n)
		switch {
		case i > len(r.Options) || (r.Options[i-1].Text == nil && r.Options[i-1].TextKK == nil):
			bad(ProblemCorrectRange, part)
		case seen[i]:
			bad(ProblemCorrectRepeat, part)
		default:
			seen[i] = true
			r.Options[i-1].Correct = true
		}
	}
}

func countCorrect(options []Option) int {
	n := 0
	for _, o := range options {
		if o.Correct {
			n++
		}
	}
	return n
}

// images читает «Картинка»: имена через «;», каждое должно быть в папке images/ архива.
func (c columns) images(cells []string, r *Row, s *Source, p *Parsed) {
	v := c.cell(cells, ColImage)
	if v == "" {
		return
	}
	bad := func(code, value string) {
		p.Problems = append(p.Problems, Problem{Row: r.Line, Column: ColImage, Code: code, Value: value})
	}
	seen := map[string]bool{}
	for part := range strings.FieldsFuncSeq(v, func(r rune) bool { return r == ';' || r == '\n' }) {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		switch {
		case seen[key]:
			bad(ProblemImageRepeat, name)
			continue
		case !s.Archive:
			bad(ProblemImagesNoZip, name)
		case !s.HasImage(name):
			bad(ProblemImageMissing, name)
		}
		seen[key] = true
		r.Images = append(r.Images, name)
	}
	if len(r.Images) > MaxImagesPerQuestion {
		bad(ProblemImagesCount, strconv.Itoa(len(r.Images)))
	}
}

// MaxImagesPerQuestion — картинок у вопроса (FR-IMG-1).
const MaxImagesPerQuestion = 10

func checkRepeatedIDs(p *Parsed) {
	seen := map[int64]int{}
	for _, r := range p.Rows {
		if r.ID == nil {
			continue
		}
		if first, dup := seen[*r.ID]; dup {
			p.Problems = append(p.Problems, Problem{Row: r.Line, Column: ColID, Code: ProblemIDRepeat, Value: fmt.Sprintf("%d (строка %d)", *r.ID, first)})
			continue
		}
		seen[*r.ID] = r.Line
	}
}

// wholeNumber читает целое: Excel хранит числа как «18342» или «18342.0».
func wholeNumber(s string) (int64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || f != math.Trunc(f) || math.Abs(f) > 1e15 {
		return 0, false
	}
	return int64(f), true
}

// decimal читает вес: десятичный разделитель — точка или запятая.
func decimal(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func parseVersion(s string) (Version, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, false
	}
	n := func(i int) int {
		v, _ := strconv.Atoi(m[i])
		return v
	}
	return Version{Major: n(1), Minor: n(2), Release: n(3)}, true // нет релиза — 0 («3.1» = «3.1.0»)
}

func parseYesNo(s string) (on, ok bool) {
	switch strings.ToLower(s) {
	case "да", "yes", "true", "1", "+":
		return true, true
	case "нет", "no", "false", "0", "-":
		return false, true
	}
	return false, false
}

func parseType(s string) (string, bool) {
	switch strings.ToLower(s) {
	case "один", "одиночный", "single":
		return "single", true
	case "несколько", "множественный", "multi":
		return "multi", true
	}
	return "", false
}
