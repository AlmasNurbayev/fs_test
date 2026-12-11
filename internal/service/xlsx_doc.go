package service

import (
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// xlsxDoc — лист выгрузки отчёта (FR-RE-1, FR-RE-3): шапка с названием и параметрами, таблица
// с закреплённой строкой заголовков и фильтром, аннулированные строки — серой заливкой. Логин и
// время выгрузки — в колонтитуле печати и в свойствах файла.
type xlsxDoc struct {
	f        *excelize.File
	title    string
	stamp    ExportStamp
	sheet    string
	row      int // следующая свободная строка текущего листа
	loc      *time.Location
	tableTop int // строка заголовков таблицы; 0 — таблицы нет
	cols     int
	done     []xlsxTable // таблицы прежних листов — для фильтра
	warning  string      // метка о правильных ответах (решение 125): под заголовком каждого листа и в колонтитуле
	meta     [][2]string // параметры шапки текущего листа: пишутся, когда известны ширины колонок
	metaTop  int
	styles   struct{ title, warning, label, value, head, cell, annulled, date, annulledDate, total int }
}

// Шапка над таблицей: подпись занимает первые колонки таблицы общей шириной не меньше
// metaLabelWidth символов, значение — остальные. Закрепляется шапка таблицы, только если над ней
// не больше maxFrozenRows строк: иначе закреплённая область займёт весь экран.
const (
	metaLabelWidth = 30
	maxFrozenRows  = 8
)

type xlsxTable struct {
	sheet          string
	top, cols, end int
}

// xlsxCell — значение ячейки; time.Time пишется датой Excel в поясе выгрузки.
type xlsxCell = any

// newXLSX создаёт книгу с одним листом и шапкой.
func newXLSX(sheet, title string, stamp ExportStamp, loc *time.Location, meta [][2]string, warning string) (*xlsxDoc, error) {
	f := excelize.NewFile()
	d := &xlsxDoc{f: f, title: title, stamp: stamp, sheet: sheet, row: 1, loc: loc, warning: warning}
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	at := stamp.At.UTC().Format(time.RFC3339)
	if err := f.SetDocProps(&excelize.DocProperties{
		Title: title, Creator: stamp.Login, LastModifiedBy: stamp.Login, Created: at, Modified: at,
		Description: "Выгрузил: " + stamp.Login + ", " + stamp.Text,
	}); err != nil {
		return nil, err
	}
	if err := d.headerFooter(); err != nil {
		return nil, err
	}
	dateFmt := "dd.mm.yyyy hh:mm"
	border := []excelize.Border{
		{Type: "left", Color: "BFBFBF", Style: 1}, {Type: "right", Color: "BFBFBF", Style: 1},
		{Type: "top", Color: "BFBFBF", Style: 1}, {Type: "bottom", Color: "BFBFBF", Style: 1},
	}
	grey := excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9D9D9"}}
	top := &excelize.Alignment{Vertical: "top", WrapText: true}
	for _, s := range []struct {
		dst   *int
		style excelize.Style
	}{
		{&d.styles.title, excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}}},
		{&d.styles.warning, excelize.Style{Font: &excelize.Font{Bold: true, Color: "C62828"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FDECEA"}}}},
		{&d.styles.label, excelize.Style{Font: &excelize.Font{Color: "595959"}, Alignment: &excelize.Alignment{Vertical: "top"}}},
		{&d.styles.value, excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", Horizontal: "left"}}},
		{&d.styles.head, excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"EDEDED"}}, Border: border, Alignment: top}},
		{&d.styles.cell, excelize.Style{Border: border, Alignment: top}},
		{&d.styles.annulled, excelize.Style{Font: &excelize.Font{Color: "595959"}, Fill: grey, Border: border, Alignment: top}},
		{&d.styles.date, excelize.Style{Border: border, Alignment: top, CustomNumFmt: &dateFmt}},
		{&d.styles.annulledDate, excelize.Style{Font: &excelize.Font{Color: "595959"}, Fill: grey, Border: border, Alignment: top, CustomNumFmt: &dateFmt}},
		{&d.styles.total, excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, Alignment: top}},
	} {
		id, err := f.NewStyle(&s.style)
		if err != nil {
			return nil, err
		}
		*s.dst = id
	}
	if err := d.heading(title, meta); err != nil {
		return nil, err
	}
	return d, nil
}

// headerFooter — колонтитул печати текущего листа: название, логин и время, страницы (FR-RE-3).
func (d *xlsxDoc) headerFooter() error {
	// В колонтитулах «&» — управляющий символ.
	esc := func(s string) string { return strings.ReplaceAll(s, "&", "&&") }
	header := "&L" + esc(d.title)
	if d.warning != "" {
		header += `&R&"-,Bold"&KC62828` + esc(d.warning)
	}
	return d.f.SetHeaderFooter(d.sheet, &excelize.HeaderFooterOptions{
		OddHeader: header,
		OddFooter: "&LВыгрузил: " + esc(d.stamp.Login) + ", " + esc(d.stamp.Text) + "&RСтр. &P из &N",
	})
}

// heading — заголовок и параметры в начале листа.
func (d *xlsxDoc) heading(title string, meta [][2]string) error {
	if err := d.set(1, d.row, title, d.styles.title); err != nil {
		return err
	}
	d.row++
	if d.warning != "" {
		if err := d.set(1, d.row, d.warning, d.styles.warning); err != nil {
			return err
		}
		d.row++
	}
	d.meta, d.metaTop = meta, d.row
	d.row += len(meta) + 1
	return nil
}

// writeMeta пишет параметры шапки по ширинам колонок таблицы (нет таблицы — две колонки).
func (d *xlsxDoc) writeMeta(widths []float64, cols int) error {
	meta := d.meta
	d.meta = nil
	if len(meta) == 0 {
		return nil
	}
	span, sum := 1, 0.0
	if len(widths) > 0 {
		sum = widths[0]
	}
	for span < cols-1 && span < len(widths) && sum < metaLabelWidth {
		sum += widths[span]
		span++
	}
	if len(widths) == 0 {
		if err := d.f.SetColWidth(d.sheet, "A", "A", metaLabelWidth); err != nil {
			return err
		}
	}
	last := max(cols, span+1)
	merge := func(row, from, to, style int, v any) error {
		if err := d.set(from, row, v, style); err != nil {
			return err
		}
		if to <= from {
			return nil
		}
		a, _ := excelize.CoordinatesToCellName(from, row)
		b, _ := excelize.CoordinatesToCellName(to, row)
		return d.f.MergeCell(d.sheet, a, b)
	}
	for i, m := range meta {
		row := d.metaTop + i
		if err := merge(row, 1, span, d.styles.label, m[0]); err != nil {
			return err
		}
		if err := merge(row, span+1, last, d.styles.value, m[1]); err != nil {
			return err
		}
	}
	return nil
}

// sheetNext начинает новый лист с заголовком; таблица прежнего листа закрывается.
func (d *xlsxDoc) sheetNext(name, title string) error {
	d.closeTable()
	if _, err := d.f.NewSheet(name); err != nil {
		return err
	}
	d.sheet, d.row = name, 1
	if err := d.headerFooter(); err != nil {
		return err
	}
	return d.heading(title, nil)
}

// closeTable запоминает таблицу текущего листа для фильтра.
func (d *xlsxDoc) closeTable() {
	if d.meta != nil {
		_ = d.writeMeta(nil, 2) // лист без таблицы: ошибки записи ячеек тут не бывает
	}
	if d.tableTop > 0 && d.row-1 > d.tableTop {
		d.done = append(d.done, xlsxTable{sheet: d.sheet, top: d.tableTop, cols: d.cols, end: d.row - 1})
	}
	d.tableTop = 0
}

// set пишет значение ячейки (col и row — с 1).
func (d *xlsxDoc) set(col, row int, v xlsxCell, style int) error {
	cell, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return err
	}
	if t, ok := v.(time.Time); ok {
		// Excel не знает поясов: пишется время на часах пояса выгрузки.
		l := t.In(d.loc)
		v = time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), 0, time.UTC)
	}
	if v != nil {
		if err := d.f.SetCellValue(d.sheet, cell, v); err != nil {
			return err
		}
	}
	if style != 0 {
		return d.f.SetCellStyle(d.sheet, cell, cell, style)
	}
	return nil
}

// table начинает таблицу: заголовки и ширины колонок в символах.
func (d *xlsxDoc) table(head []string, widths []float64) error {
	d.tableTop, d.cols = d.row, len(head)
	for i, h := range head {
		if err := d.set(i+1, d.row, h, d.styles.head); err != nil {
			return err
		}
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return err
		}
		if i < len(widths) {
			if err := d.f.SetColWidth(d.sheet, col, col, widths[i]); err != nil {
				return err
			}
		}
	}
	if err := d.writeMeta(widths, len(head)); err != nil {
		return err
	}
	// При печати строка заголовков повторяется на каждой странице.
	ref := "'" + d.sheet + "'!$" + strconv.Itoa(d.row) + ":$" + strconv.Itoa(d.row)
	if err := d.f.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Titles", RefersTo: ref, Scope: d.sheet}); err != nil {
		return err
	}
	d.row++
	if d.row-1 > maxFrozenRows {
		return nil
	}
	top, _ := excelize.CoordinatesToCellName(1, d.row)
	return d.f.SetPanes(d.sheet, &excelize.Panes{Freeze: true, YSplit: d.row - 1, TopLeftCell: top, ActivePane: "bottomLeft"})
}

// add — строка таблицы; annulled — серая заливка (FR-RE-1).
func (d *xlsxDoc) add(cells []xlsxCell, annulled bool) error {
	return d.addStyled(cells, annulled, false)
}

// addTotal — итоговая строка таблицы жирным; в фильтр не входит.
func (d *xlsxDoc) addTotal(cells []xlsxCell) error {
	d.closeTable()
	return d.addStyled(cells, false, true)
}

func (d *xlsxDoc) addStyled(cells []xlsxCell, annulled, total bool) error {
	for i, v := range cells {
		style := d.styles.cell
		if total {
			style = d.styles.total
		}
		_, isTime := v.(time.Time)
		switch {
		case annulled && isTime:
			style = d.styles.annulledDate
		case annulled:
			style = d.styles.annulled
		case isTime:
			style = d.styles.date
		}
		if err := d.set(i+1, d.row, v, style); err != nil {
			return err
		}
	}
	d.row++
	return nil
}

// bytes — готовый файл; у таблиц — фильтр по заголовкам.
func (d *xlsxDoc) bytes() ([]byte, error) {
	d.closeTable()
	for _, t := range d.done {
		from, _ := excelize.CoordinatesToCellName(1, t.top)
		to, _ := excelize.CoordinatesToCellName(t.cols, t.end)
		if err := d.f.AutoFilter(t.sheet, from+":"+to, nil); err != nil {
			return nil, err
		}
	}
	d.f.SetActiveSheet(0)
	buf, err := d.f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), d.f.Close()
}
