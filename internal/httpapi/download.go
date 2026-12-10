package httpapi

import (
	"mime"
	"net/http"
	"strconv"
)

// writeDownload отдаёт файл выгрузки: имя с кириллицей кодируется в filename* (RFC 6266),
// копии в кешах не остаются (FR-RE-3: файл привязан к тому, кто выгрузил).
func writeDownload(w http.ResponseWriter, contentType, name string, data []byte) {
	header := w.Header()
	header.Set("Content-Type", contentType)
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// writePDF отдаёт PDF.
func writePDF(w http.ResponseWriter, name string, data []byte) {
	writeDownload(w, "application/pdf", name, data)
}
