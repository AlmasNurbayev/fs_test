package importer

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

// book собирает XLSX: первая строка — заголовки, дальше строки как есть. Ячейки со строками
// пишутся строками, значения, заданные как int и float64, — числами, как делает Excel.
func book(t *testing.T, sheet string, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if sheet != "Sheet1" {
		if _, err := f.NewSheet(sheet); err != nil {
			t.Fatal(err)
		}
		if err := f.DeleteSheet("Sheet1"); err != nil {
			t.Fatal(err)
		}
	}
	for i, row := range rows {
		for j, v := range row {
			cell, err := excelize.CoordinatesToCellName(j+1, i+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// archive собирает ZIP из записей «имя → содержимое».
func archive(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var header = []any{"ID", "Версия с", "Версия по", "Вопрос", "Вопрос (каз)", "Тип", "Ответ 1", "Ответ 2", "Ответ 3",
	"Ответ 1 (каз)", "Ответ 2 (каз)", "Ответ 3 (каз)", "Правильные", "Баллы", "Сложность", "Картинка", "Пояснение", "Пояснение (каз)", "Активен"}

// parseBook открывает и разбирает книгу.
func parseBook(t *testing.T, data []byte) (*Parsed, error) {
	t.Helper()
	src, err := Open(data)
	if err != nil {
		return nil, err
	}
	return Parse(src)
}
