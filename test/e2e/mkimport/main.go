// Команда mkimport собирает файл импорта для E2E-теста (scripts/e2e.sh): ZIP с книгой Excel
// по формату разд. 5 требований и картинкой в images/. Три вопроса на русском и казахском;
// правильные варианты начинаются с «Верно» и «Дұрыс», чтобы тест в браузере находил их по тексту.
// Использование: go run ./test/e2e/mkimport <файл.zip>
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"github.com/xuri/excelize/v2"
)

var header = []any{"ID", "Вопрос", "Вопрос (каз)", "Тип", "Ответ 1", "Ответ 2", "Ответ 3",
	"Ответ 1 (каз)", "Ответ 2 (каз)", "Ответ 3 (каз)", "Правильные", "Баллы", "Сложность", "Картинка",
	"Пояснение", "Пояснение (каз)", "Активен"}

var rows = [][]any{
	{nil, "E2E: сколько дней длится ежегодный отпуск?", "E2E: жыл сайынғы демалыс неше күн?", "один",
		"Верно: 24", "Неверно: 10", "Неверно: 5", "Дұрыс: 24", "Қате: 10", "Қате: 5", "1", 1, nil, nil,
		"Минимальный отпуск — 24 календарных дня.", nil, "да"},
	{nil, "E2E: какие документы нужны для приёма?", "E2E: жұмысқа қабылдауға қандай құжаттар керек?", "несколько",
		"Верно: заявление", "Верно: удостоверение", "Неверно: фото", "Дұрыс: өтініш", "Дұрыс: куәлік", "Қате: фото", "1;2", 2, nil, nil,
		nil, nil, "да"},
	{nil, "E2E: что изображено на схеме?", "E2E: сызбада не бейнеленген?", "один",
		"Неверно: отчёт", "Верно: схема", "Неверно: приказ", "Қате: есеп", "Дұрыс: сызба", "Қате: бұйрық", "2", 1, nil, "схема.png",
		nil, nil, "да"},
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "использование: mkimport <файл.zip>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "mkimport:", err)
		os.Exit(1)
	}
}

func run(path string) error {
	book, err := workbook()
	if err != nil {
		return err
	}
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for x := 10; x < 110; x++ {
		img.Set(x, 30, color.RGBA{R: 0x1f, G: 0x5f, B: 0xbf, A: 0xff})
	}
	if err := png.Encode(&pic, img); err != nil {
		return err
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for name, data := range map[string][]byte{"вопросы.xlsx": book, "images/схема.png": pic.Bytes()} {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o600) //nolint:gosec // G703: путь задаёт scripts/e2e.sh, утилита только для тестов
}

func workbook() ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", "Вопросы"); err != nil {
		return nil, err
	}
	for i, row := range append([][]any{header}, rows...) {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return nil, err
		}
		if err := f.SetSheetRow("Вопросы", cell, &row); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
