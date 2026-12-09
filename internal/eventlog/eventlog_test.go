package eventlog

import (
	"testing"
	"time"
)

func part(y int) Partition {
	return Partition{Name: PartitionName(y), From: yearStart(y), To: yearStart(y + 1)}
}

func at(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func TestParseBound(t *testing.T) {
	for _, tc := range []struct {
		expr     string
		from, to time.Time
	}{
		{"FOR VALUES FROM ('2026-01-01 00:00:00+00') TO ('2027-01-01 00:00:00+00')", yearStart(2026), yearStart(2027)},
		// Пояс сеанса не UTC: границы те же моменты времени.
		{"FOR VALUES FROM ('2026-01-01 05:00:00+05') TO ('2027-01-01 05:00:00+05')", yearStart(2026), yearStart(2027)},
		{"FOR VALUES FROM ('2026-01-01 05:30:00+05:30') TO ('2027-01-01 05:30:00+05:30')", yearStart(2026), yearStart(2027)},
	} {
		from, to, err := ParseBound(tc.expr)
		if err != nil || !from.Equal(tc.from) || !to.Equal(tc.to) {
			t.Errorf("%s: %v %v %v", tc.expr, from, to, err)
		}
	}
	for _, bad := range []string{"DEFAULT", "FOR VALUES IN (1)", "FOR VALUES FROM ('x') TO ('y')"} {
		if _, _, err := ParseBound(bad); err == nil {
			t.Errorf("%q: ждали ошибку", bad)
		}
	}
}

func TestPartitionYear(t *testing.T) {
	if y, ok := part(2030).Year(); !ok || y != 2030 {
		t.Fatalf("год секции: %d %v", y, ok)
	}
	half := Partition{Name: "x", From: yearStart(2030), To: yearStart(2030).AddDate(0, 6, 0)}
	if _, ok := half.Year(); ok {
		t.Fatal("полугодовая секция не годовая")
	}
}

func TestMakePlan(t *testing.T) {
	parts := []Partition{part(2026), part(2027), part(2028), part(2029)}

	// 2026, три года вперёд: всё до 2029 уже есть, ничего не делаем.
	if p := MakePlan(at(2026, 12, 9), parts, 3, 3); len(p.Drop) != 0 || len(p.Create) != 0 {
		t.Fatalf("2026: %+v", p)
	}
	// 2027: появляется 2030; четыре года вперёд в 2026-м — тоже только 2030.
	if p := MakePlan(at(2027, 1, 5), parts, 3, 3); len(p.Create) != 1 || p.Create[0] != 2030 {
		t.Fatalf("2027: %+v", p)
	}
	if p := MakePlan(at(2026, 12, 9), parts, 3, 4); len(p.Create) != 1 || p.Create[0] != 2030 {
		t.Fatalf("2026, 4 года: %+v", p)
	}

	// Секция 2026 кончается 1.1.2027; срок 3 года — удаляется с 1.1.2030, не раньше.
	if p := MakePlan(at(2029, 12, 31), parts, 3, 0); len(p.Drop) != 0 {
		t.Fatalf("31.12.2029 рано удалять: %+v", p.Drop)
	}
	p := MakePlan(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), parts, 3, 0)
	if len(p.Drop) != 1 || p.Drop[0].Name != "attempt_events_2026" {
		t.Fatalf("1.1.2030: %+v", p.Drop)
	}
	// Срок 1 год, июнь 2029: 2028-й ещё хранит события моложе года, уходят 2026 и 2027 — по порядку.
	p = MakePlan(at(2029, 6, 1), parts, 1, 0)
	if len(p.Drop) != 2 || p.Drop[0].Name != "attempt_events_2026" || p.Drop[1].Name != "attempt_events_2027" {
		t.Fatalf("срок 1 год: %+v", p.Drop)
	}
	// Текущий год не удаляется ни при каком сроке.
	for _, d := range MakePlan(at(2029, 6, 1), parts, 1, 0).Drop {
		if d.Name == "attempt_events_2029" {
			t.Fatal("удалена секция текущего года")
		}
	}
	// Уже существующие секции не создаются повторно; пропуск в середине создаётся.
	p = MakePlan(at(2027, 1, 1), []Partition{part(2027), part(2029)}, 3, 2)
	if len(p.Create) != 1 || p.Create[0] != 2028 {
		t.Fatalf("пропущенный год: %+v", p.Create)
	}
	// Нестандартные границы в плане не участвуют.
	odd := Partition{Name: "odd", From: yearStart(2020), To: yearStart(2020).AddDate(0, 3, 0)}
	if p := MakePlan(at(2026, 1, 1), []Partition{odd}, 3, 0); len(p.Drop) != 0 {
		t.Fatalf("нестандартная секция удалена: %+v", p.Drop)
	}
}

func TestCheck(t *testing.T) {
	parts := []Partition{part(2026), part(2027)}
	if p := Check(at(2026, 12, 9), parts); len(p) != 0 {
		t.Fatalf("до конца 22 дня, но секция 2027 есть: %+v", p)
	}
	if p := Check(at(2026, 6, 1), []Partition{part(2026)}); len(p) != 0 {
		t.Fatalf("до конца года далеко: %+v", p)
	}
	p := Check(at(2026, 12, 9), []Partition{part(2026)})
	if len(p) != 1 || p[0].Code != ProblemNoNext {
		t.Fatalf("конец года без следующей секции: %+v", p)
	}
	// Ровно 30 дней до конца года — ещё рано, 29 — уже пора.
	if p := Check(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), []Partition{part(2026)}); len(p) != 0 {
		t.Fatalf("за 30 дней: %+v", p)
	}
	p = Check(at(2027, 3, 1), []Partition{part(2026)})
	if len(p) != 1 || p[0].Code != ProblemNoCurrent {
		t.Fatalf("нет секции текущего года: %+v", p)
	}
}
