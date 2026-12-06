package repo

// Page — страница списка (NFR-P-5).
type Page struct {
	Limit  int
	Offset int
}

// Sort — сортировка списка: поле из белого списка и направление (NFR-P-5).
type Sort struct {
	Field string
	Desc  bool
}

// SQL — выражение ORDER BY для поля из allowed; неизвестное поле заменяется на def.
// В запрос попадают только значения из allowed, не ввод пользователя.
func (s Sort) SQL(allowed map[string]string, def string) string {
	expr, ok := allowed[s.Field]
	if !ok {
		expr = allowed[def]
	}
	if s.Desc {
		return expr + " DESC"
	}
	return expr + " ASC"
}
