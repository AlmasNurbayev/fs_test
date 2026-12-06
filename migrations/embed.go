// Package migrations встраивает SQL-миграции в бинарники (NFR-M-2).
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// FS — файлы миграций вида NNNNNN_name.up.sql / NNNNNN_name.down.sql.
//
//go:embed *.sql
var FS embed.FS

// Latest возвращает номер последней миграции. API сверяет с ним версию схемы при старте.
func Latest() (uint, error) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		return 0, err
	}
	var latest uint
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return 0, fmt.Errorf("миграция %q: нет номера перед «_»", name)
		}
		v, err := strconv.ParseUint(prefix, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("миграция %q: номер не число: %w", name, err)
		}
		latest = max(latest, uint(v))
	}
	if latest == 0 {
		return 0, fmt.Errorf("миграции не найдены")
	}
	return latest, nil
}
