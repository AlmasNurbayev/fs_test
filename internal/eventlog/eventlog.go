// Package eventlog обслуживает секции журнала событий попыток (FR-AC-12, FR-AC-13):
// планирует создание секций на следующие годы и удаление устаревших, переносит строки из
// защитной секции и проверяет, что секции на текущий и следующий год есть (для /readyz).
//
// Планирование — чистые функции без БД; работа с базой — в maintain.go.
package eventlog

import (
	"fmt"
	"regexp"
	"slices"
	"time"
)

// Table — секционированная таблица журнала; секции называются Table_ГГГГ.
const Table = "attempt_events"

// Partition — годовая секция журнала: [From, To) в UTC.
type Partition struct {
	Name     string
	From, To time.Time
}

// Year — календарный год секции; ok = false, если границы не равны ровно одному году.
func (p Partition) Year() (year int, ok bool) {
	y := p.From.Year()
	if !p.From.Equal(yearStart(y)) || !p.To.Equal(yearStart(y+1)) {
		return 0, false
	}
	return y, true
}

func yearStart(y int) time.Time { return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC) }

// PartitionName — имя секции года, как у секций первой миграции.
func PartitionName(year int) string { return fmt.Sprintf("%s_%d", Table, year) }

var boundRe = regexp.MustCompile(`FROM \('([^']+)'\) TO \('([^']+)'\)`)

// ParseBound разбирает границы из pg_get_expr(relpartbound): «FOR VALUES FROM ('…') TO ('…')».
func ParseBound(expr string) (from, to time.Time, err error) {
	m := boundRe.FindStringSubmatch(expr)
	if m == nil {
		return from, to, fmt.Errorf("не разобрать границы секции %q", expr)
	}
	if from, err = parseTime(m[1]); err != nil {
		return from, to, err
	}
	if to, err = parseTime(m[2]); err != nil {
		return from, to, err
	}
	return from, to, nil
}

// Формат зависит от пояса сеанса и версии: «+00», «+05», «+05:30», «Z» не встречается.
var timeLayouts = []string{"2006-01-02 15:04:05-07", "2006-01-02 15:04:05-07:00", "2006-01-02 15:04:05.999999-07"}

func parseTime(s string) (time.Time, error) {
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("не разобрать время границы %q", s)
}

// Plan — что нужно сделать с секциями.
type Plan struct {
	Create []int       // годы, для которых нет секции
	Drop   []Partition // секции, все события которых старше срока хранения
}

// MakePlan строит план на момент now. Создаются секции с текущего года на ahead лет вперёд
// включительно, которых ещё нет. Удаляется секция года, если её конец (1 января следующего
// года) старше срока хранения: события не живут меньше retentionYears лет. Секции с границами
// не в один год и защитная в плане не участвуют.
func MakePlan(now time.Time, parts []Partition, retentionYears, ahead int) Plan {
	now = now.UTC()
	have := map[int]bool{}
	var p Plan
	for _, part := range parts {
		y, ok := part.Year()
		if !ok {
			continue
		}
		have[y] = true
		if !part.To.AddDate(retentionYears, 0, 0).After(now) {
			p.Drop = append(p.Drop, part)
		}
	}
	for y := now.Year(); y <= now.Year()+ahead; y++ {
		if !have[y] {
			p.Create = append(p.Create, y)
		}
	}
	slices.SortFunc(p.Drop, func(a, b Partition) int { return a.From.Compare(b.From) })
	return p
}

// Problem — замечание проверки готовности.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Коды замечаний.
const (
	ProblemNoCurrent = "event_log_no_current_partition"
	ProblemNoNext    = "event_log_no_next_partition"
)

// renewDays — за сколько дней до конца года уже нужна секция следующего года (FR-AC-13).
const renewDays = 30

// Check проверяет секции для /readyz: нет секции на текущий год или до конца года меньше
// 30 дней, а секции на следующий нет. События при этом не теряются — их принимает защитная
// секция, но чистка по годам перестаёт работать.
func Check(now time.Time, parts []Partition) []Problem {
	now = now.UTC()
	have := map[int]bool{}
	for _, part := range parts {
		if y, ok := part.Year(); ok {
			have[y] = true
		}
	}
	var out []Problem
	y := now.Year()
	if !have[y] {
		out = append(out, Problem{ProblemNoCurrent, fmt.Sprintf("нет секции журнала событий на %d год: события идут в защитную секцию, запустите eventlog", y)})
	}
	if left := yearStart(y + 1).Sub(now); left < renewDays*24*time.Hour && !have[y+1] {
		out = append(out, Problem{ProblemNoNext, fmt.Sprintf("до конца года осталось меньше %d дней, а секции на %d год нет: запустите eventlog", renewDays, y+1)})
	}
	return out
}
