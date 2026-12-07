package service

import (
	"strings"

	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Причины совпадения при автогенерации сотрудников (решение 70).
const (
	// Табельный номер уже у сотрудника клиента — жёсткий запрет (examinees_client_personnel_no_uq).
	DupPersonnelNoTaken = "personnel_no_taken"
	// Табельный номер повторяется в самом списке — жёсткий запрет.
	DupPersonnelNoRepeated = "personnel_no_repeated"
	// ФИО совпадает с сотрудником клиента — создать можно, если пользователь подтвердил.
	DupNameExists = "name_exists"
	// ФИО повторяется в самом списке — создать можно, если пользователь подтвердил.
	DupNameRepeated = "name_repeated"
)

// NewPerson — строка списка автогенерации (FR-CL-7).
type NewPerson struct {
	FullName    string
	PersonnelNo *string
	// AllowNameMatch — пользователь подтвердил, что это другой человек с тем же ФИО (тёзка).
	AllowNameMatch bool
}

// Duplicate — совпадение строки списка с сотрудником клиента или с более ранней строкой.
type Duplicate struct {
	Row       int            // индекс строки в запросе
	Reason    string         // Dup*
	Hard      bool           // true — строку нельзя создать, даже с подтверждением
	Existing  *repo.Examinee // совпавший сотрудник клиента
	SameAsRow *int           // совпавшая более ранняя строка списка
}

// NameKey — ФИО для сравнения: без учёта регистра, лишних пробелов и разницы «ё/е».
func NameKey(s string) string {
	s = strings.Join(strings.Fields(strings.ToLower(s)), " ")
	return strings.ReplaceAll(s, "ё", "е")
}

// FindDuplicates сравнивает список с сотрудниками клиента (включая заблокированных)
// и сам с собой. Совпадение табельного номера — жёсткое, ФИО — мягкое: строка с
// AllowNameMatch по ФИО не проверяется (решение 70).
func FindDuplicates(rows []NewPerson, existing []repo.Examinee) []Duplicate {
	byNo := map[string]*repo.Examinee{}
	byName := map[string]*repo.Examinee{}
	for i := range existing {
		x := &existing[i]
		if x.PersonnelNo != nil {
			byNo[*x.PersonnelNo] = x
		}
		if k := NameKey(x.FullName); byName[k] == nil {
			byName[k] = x
		}
	}
	rowByNo := map[string]int{}
	rowByName := map[string]int{}
	var out []Duplicate
	for i, r := range rows {
		if r.PersonnelNo != nil {
			no := *r.PersonnelNo
			if x := byNo[no]; x != nil {
				out = append(out, Duplicate{Row: i, Reason: DupPersonnelNoTaken, Hard: true, Existing: x})
			} else if j, ok := rowByNo[no]; ok {
				out = append(out, Duplicate{Row: i, Reason: DupPersonnelNoRepeated, Hard: true, SameAsRow: &j})
			} else {
				rowByNo[no] = i
			}
		}
		k := NameKey(r.FullName)
		if !r.AllowNameMatch {
			if x := byName[k]; x != nil {
				out = append(out, Duplicate{Row: i, Reason: DupNameExists, Existing: x})
			} else if j, ok := rowByName[k]; ok {
				out = append(out, Duplicate{Row: i, Reason: DupNameRepeated, SameAsRow: &j})
			}
		}
		if _, ok := rowByName[k]; !ok {
			rowByName[k] = i
		}
	}
	return out
}

// duplicatesDetails — details ошибки examinee_duplicates для API.
func duplicatesDetails(dups []Duplicate) map[string]any {
	rows := make([]map[string]any, 0, len(dups))
	for _, d := range dups {
		row := map[string]any{"row": d.Row, "reason": d.Reason, "hard": d.Hard}
		if d.Existing != nil {
			row["examinee"] = map[string]any{
				"id": d.Existing.ID, "login": d.Existing.Login, "full_name": d.Existing.FullName,
				"personnel_no": d.Existing.PersonnelNo, "is_active": d.Existing.IsActive,
			}
		}
		if d.SameAsRow != nil {
			row["same_as_row"] = *d.SameAsRow
		}
		rows = append(rows, row)
	}
	return map[string]any{"rows": rows}
}
