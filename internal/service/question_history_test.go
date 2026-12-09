package service

import (
	"slices"
	"testing"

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
