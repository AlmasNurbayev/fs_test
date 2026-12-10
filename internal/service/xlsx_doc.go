package service

import (
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// xlsxDoc — лист выгрузки отчёта (FR-RE-1, FR-RE-3): шапка с названием и параметрами, таблица
// с закреплённой строкой заголовков и фильтром, аннулированные строки — серой заливкой. Логин и
// время выгрузки — в колонтитуле печати и в свойствах файла.
type xlsxDoc struct {
	f        *excelize.File
	sheet    string
	row      int // следующая свободная строка
	loc      *time.Location
	tableTop int // строка заголовков таблицы; 0 — таблицы нет
	cols     int
	styles   struct{ title, label, head, cell, annulled, date, annulledDate int }
}

// xlsxCell — значение ячейки; time.Time пишется датой Excel в поясе выгрузки.
type xlsxCell = any

// newXLSX создаёт книгу с одним листом и шапкой.
func newXLSX(sheet, title string, stamp ExportStamp, loc *time.Location, meta [][2]string) (*xlsxDoc, error) {
	f := excelize.NewFile()
	d := &xlsxDoc{f: f, sheet: sheet, row: 1, loc: loc}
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
	// В колонтитулах «&» — управляющий символ.
	esc := func(s string) string { return strings.ReplaceAll(s, "&", "&&") }
	if err := f.SetHeaderFooter(sheet, &excelize.HeaderFooterOptions{
		OddHeader: "&L" + esc(title),
		OddFooter: "&LВыгрузил: " + esc(stamp.Login) + ", " + esc(stamp.Text) + "&RСтр. &P из &N",
	}); err != nil {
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
		{&d.styles.label, excelize.Style{Font: &excelize.Font{Color: "595959"}, Alignment: top}},
		{&d.styles.head, excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"EDEDED"}}, Border: border, Alignment: top}},
		{&d.styles.cell, excelize.Style{Border: border, Alignment: top}},
		{&d.styles.annulled, excelize.Style{Font: &excelize.Font{Color: "595959"}, Fill: grey, Border: border, Alignment: top}},
		{&d.styles.date, excelize.Style{Border: border, Alignment: top, CustomNumFmt: &dateFmt}},
		{&d.styles.annulledDate, excelize.Style{Font: &excelize.Font{Color: "595959"}, Fill: grey, Border: border, Alignment: top, CustomNumFmt: &dateFmt}},
	} {
		id, err := f.NewStyle(&s.style)
		if err != nil {
			return nil, err
		}
		*s.dst = id
	}
	if err := d.set(1, d.row, title, d.styles.title); err != nil {
		return nil, err
	}
	d.row++
	for _, m := range meta {
		if err := d.set(1, d.row, m[0], d.styles.label); err != nil {
			return nil, err
		}
		if err := d.set(2, d.row, m[1], 0); err != nil {
			return nil, err
		}
		d.row++
	}
	d.row++
	return d, nil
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
	d.row++
	top, _ := excelize.CoordinatesToCellName(1, d.row)
	return d.f.SetPanes(d.sheet, &excelize.Panes{Freeze: true, YSplit: d.row - 1, TopLeftCell: top, ActivePane: "bottomLeft"})
}

// add — строка таблицы; annulled — серая заливка (FR-RE-1).
func (d *xlsxDoc) add(cells []xlsxCell, annulled bool) error {
	for i, v := range cells {
		style := d.styles.cell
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

// bytes — готовый файл; у таблицы — фильтр по заголовкам.
func (d *xlsxDoc) bytes() ([]byte, error) {
	if d.tableTop > 0 && d.row-1 > d.tableTop {
		from, _ := excelize.CoordinatesToCellName(1, d.tableTop)
		to, _ := excelize.CoordinatesToCellName(d.cols, d.row-1)
		if err := d.f.AutoFilter(d.sheet, from+":"+to, nil); err != nil {
			return nil, err
		}
	}
	buf, err := d.f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), d.f.Close()
}
