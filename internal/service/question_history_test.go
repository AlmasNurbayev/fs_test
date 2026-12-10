package service

import (
	"slices"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/importer"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

func strp(s string) *string { return &s }

// FR-AUD-1: в историю попадают только поля, которые правка действительно меняет.
func TestChangedFields(t *testing.T) {
	cur := repo.Question{TopicID: 1, QuestionContent: repo.QuestionContent{
		Type: "single", Text: strp("Текст"), Weight: 1,
		Options:  []repo.Option{{Text: strp("А"), IsCorrect: true}, {Text: strp("Б")}},
		ImageIDs: []int64{5},
	}}
	same := cur.QuestionContent
	if got := changedFields(cur, 1, same); len(got) != 0 {
		t.Errorf("без правок: %v", got)
	}
	next := same
	next.Text = strp("Новый текст") // другой указатель с тем же значением поля не меняет
	next.TextKK = strp("Мәтін")
	next.Weight = 2
	next.Options = []repo.Option{{Text: strp("А")}, {Text: strp("Б"), IsCorrect: true}}
	next.ImageIDs = nil
	got := changedFields(cur, 2, next)
	want := []string{"topic_id", "text", "text_kk", "weight", "options", "images"}
	if !slices.Equal(got, want) {
		t.Errorf("изменённые поля: %v, ждали %v", got, want)
	}
	if e := questionUpdated(1, 7, nil, nil); e != nil {
		t.Errorf("пустая правка дала запись: %v", e)
	}
	imp := int64(3)
	if e := questionUpdated(1, 7, got, &imp); e == nil || e.Diff["import_id"] != imp {
		t.Errorf("запись об изменении импортом: %v", e)
	}
}

// Решение 112: картинка с именем из выгрузки этого вопроса и без файла в загрузке остаётся
// прежней; чужое, неизвестное или с другим расширением имя не подходит.
func TestKeptImages(t *testing.T) {
	id := int64(42)
	book, err := importer.ExportBook([]importer.Row{{ID: &id, Text: strp("В"), Type: "single", Weight: 1, Active: true,
		Options: []importer.Option{{Text: strp("А"), Correct: true}, {Text: strp("Б")}}}}, "Тема")
	if err != nil {
		t.Fatal(err)
	}
	src, err := importer.Open(book)
	if err != nil {
		t.Fatal(err)
	}
	cur := &repo.Question{ID: 42, Images: []repo.Image{{ID: 7, Mime: "image/png"}, {ID: 8, Mime: "image/jpeg"}}}
	row := importer.Row{ID: &id, Images: []string{"Q42_1.PNG", "q42_2.jpg", "q42_3.png", "q43_1.png", "q42_2.png", "схема.png"}}
	kept := keptImages(row, cur, src)
	if len(kept) != 2 || kept["q42_1.png"].ID != 7 || kept["q42_2.jpg"].ID != 8 {
		t.Errorf("прежние картинки: %v", kept)
	}
	if keptImages(row, nil, src) != nil {
		t.Error("без обновляемого вопроса картинки не сохраняются")
	}
	problems := []importer.Problem{
		{Row: 2, Column: importer.ColImage, Code: importer.ProblemImagesNoZip, Value: "Q42_1.PNG"},
		{Row: 2, Column: importer.ColImage, Code: importer.ProblemImagesNoZip, Value: "q43_1.png"},
	}
	if got := dropKeptImageProblems(problems, kept); len(got) != 1 || got[0].Value != "q43_1.png" {
		t.Errorf("проблемы: %v", got)
	}
}
