// Команда mkimport собирает файл импорта для E2E-теста (scripts/e2e.sh): ZIP с книгой Excel
// по формату разд. 5 требований и картинкой в images/. Три вопроса на русском и казахском;
// правильные варианты начинаются с «Верно» и «Дұрыс», чтобы тест в браузере находил их по тексту.
// Использование: go run ./test/e2e/mkimport <файл.zip>
package main

import (
	"fmt"
	"os"

	"github.com/AlmasNurbayev/fs_test/test/fixtures"
)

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
	book, err := fixtures.Book(rows)
	if err != nil {
		return err
	}
	pic, err := fixtures.PNG(1)
	if err != nil {
		return err
	}
	data, err := fixtures.Zip(book, map[string][]byte{"схема.png": pic})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600) //nolint:gosec // G703: путь задаёт scripts/e2e.sh, утилита только для тестов
}
