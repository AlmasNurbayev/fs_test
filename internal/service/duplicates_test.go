package service

import (
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

func TestNameKey(t *testing.T) {
	if NameKey("  Сёмин   АЛЕКСЕЙ ") != NameKey("семин алексей") {
		t.Fatal("ФИО сравниваются без регистра, лишних пробелов и разницы ё/е")
	}
	if NameKey("Иванов Иван") == NameKey("Иванов Илья") {
		t.Fatal("разные ФИО не должны совпадать")
	}
}

// Решение 70: табельный номер — жёсткий запрет, ФИО — по подтверждению пользователя.
func TestFindDuplicates(t *testing.T) {
	existing := []repo.Examinee{
		{ID: 10, FullName: "Иванов Иван", PersonnelNo: new("007")},
		{ID: 11, FullName: "Петров Пётр", IsActive: false},
	}
	rows := []NewPerson{
		{FullName: "Сидоров Сидор", PersonnelNo: new("007")}, // 0: номер занят
		{FullName: "петров петр"},                            // 1: ФИО есть у клиента
		{FullName: "Петров Пётр", AllowNameMatch: true},      // 2: тёзка подтверждён
		{FullName: "Новиков Ник", PersonnelNo: new("100")},   // 3: без совпадений
		{FullName: "Новиков  Ник", PersonnelNo: new("100")},  // 4: номер и ФИО повторяют строку 3
		{FullName: "Орлов Олег", PersonnelNo: new("200")},    // 5: без совпадений
	}
	got := FindDuplicates(rows, existing)
	type key struct {
		row    int
		reason string
	}
	want := map[key]bool{
		{0, DupPersonnelNoTaken}:    true,
		{1, DupNameExists}:          false,
		{4, DupPersonnelNoRepeated}: true,
		{4, DupNameRepeated}:        false,
	}
	if len(got) != len(want) {
		t.Fatalf("совпадений %d, ожидалось %d: %+v", len(got), len(want), got)
	}
	for _, d := range got {
		hard, ok := want[key{d.Row, d.Reason}]
		if !ok {
			t.Errorf("лишнее совпадение: %+v", d)
			continue
		}
		if d.Hard != hard {
			t.Errorf("строка %d, %s: hard = %v", d.Row, d.Reason, d.Hard)
		}
		switch d.Reason {
		case DupPersonnelNoTaken:
			if d.Existing == nil || d.Existing.ID != 10 {
				t.Errorf("номер должен совпасть с сотрудником 10: %+v", d)
			}
		case DupNameExists:
			if d.Existing == nil || d.Existing.ID != 11 {
				t.Errorf("ФИО должно совпасть с заблокированным сотрудником 11: %+v", d)
			}
		case DupPersonnelNoRepeated, DupNameRepeated:
			if d.SameAsRow == nil || *d.SameAsRow != 3 {
				t.Errorf("повтор строки 3: %+v", d)
			}
		}
	}
}
