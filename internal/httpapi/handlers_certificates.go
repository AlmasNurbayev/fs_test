package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// certificateDTO — сертификат попытки (FR-RE-6); revoked_at — недействителен после аннулирования.
type certificateDTO struct {
	ID        int64      `json:"id"`
	Number    string     `json:"number"`
	IssuedAt  time.Time  `json:"issued_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

func toCertificate(c *repo.Certificate) *certificateDTO {
	if c == nil {
		return nil
	}
	return &certificateDTO{ID: c.ID, Number: c.Number, IssuedAt: c.IssuedAt.UTC(), RevokedAt: utcPtr(c.RevokedAt)}
}

// certificateRefDTO — действующий сертификат в строке таблицы или списка: номер для ссылки.
type certificateRefDTO struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
}

func toCertificateRef(id *int64, number *string) *certificateRefDTO {
	if id == nil || number == nil {
		return nil
	}
	return &certificateRefDTO{ID: *id, Number: *number}
}

// certificateRowDTO — строка реестра: сертификат и его попытка.
type certificateRowDTO struct {
	certificateDTO
	Attempt attemptRowDTO `json:"attempt"`
}

// certificates — GET /certificates: реестр сертификатов (FR-RE-6, решение 130).
func (h *reportHandlers) certificates(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	query := r.URL.Query()
	f := repo.CertificateFilter{Page: page, Status: query.Get("status")}
	if query.Get("sort") == "" {
		f.Sort = repo.Sort{Field: "issued_at", Desc: true}
	} else if f.Sort, err = querySort(r, repo.CertificateSorts, "issued_at"); err != nil {
		WriteError(w, r, err)
		return
	}
	if f.Query, err = querySearch(r); err != nil {
		WriteError(w, r, err)
		return
	}
	for name, dst := range map[string]*int64{"client_id": &f.ClientID, "project_id": &f.ProjectID, "test_id": &f.TestID} {
		if v := query.Get(name); v != "" {
			if *dst, err = strconv.ParseInt(v, 10, 64); err != nil || *dst < 1 {
				WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name}))
				return
			}
		}
	}
	if f.Status != "" && !slices.Contains(repo.CertificateStatuses, f.Status) {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "status"}))
		return
	}
	for name, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if *dst, err = queryTime(r, name); err != nil {
			WriteError(w, r, err)
			return
		}
	}
	list, total, err := h.svc.Certificates(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]certificateRowDTO, len(list))
	for i, c := range list {
		items[i] = certificateRowDTO{certificateDTO: *toCertificate(&c.Certificate), Attempt: toAttemptRow(c.Attempt)}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// certificatePDF — GET /certificates/{certificateId}/pdf.
func (h *reportHandlers) certificatePDF(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "certificateId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := h.svc.CertificatePDF(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, f)
}

// myCertificatePDF — GET /me/certificates/{certificateId}/pdf: свой действующий сертификат.
func (h *reportHandlers) myCertificatePDF(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "certificateId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := h.svc.MyCertificatePDF(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, f)
}

// setCertificates — PUT /tests/{testId}/certificates: выдача сертификатов, и у назначенного
// тестирования (решение 130); issued — сколько выдано сейчас уже сдавшим.
func (h *testHandlers) setCertificates(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var in struct {
		IssueCertificate *bool `json:"issue_certificate"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, err)
		return
	}
	if in.IssueCertificate == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"issue_certificate": "required"}))
		return
	}
	c, issued, err := h.svc.SetCertificates(r.Context(), PrincipalFrom(r.Context()), id, *in.IssueCertificate)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"test": toTest(c), "issued": issued})
}

type certificateSettingsDTO struct {
	NumberFormat string `json:"number_format"`
	Example      string `json:"example"`
}

// getCertificateSettings — GET /settings/certificates: формат номера.
func (h *settingsHandlers) getCertificateSettings(w http.ResponseWriter, r *http.Request) {
	c, err := h.organizer.CertificateSettings(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, certificateSettingsDTO{NumberFormat: c.Format, Example: c.Example})
}

// updateCertificateSettings — PUT /settings/certificates: новый формат действует на новые номера.
func (h *settingsHandlers) updateCertificateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NumberFormat string `json:"number_format"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.organizer.SetCertificateFormat(r.Context(), PrincipalFrom(r.Context()), in.NumberFormat)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, certificateSettingsDTO{NumberFormat: c.Format, Example: c.Example})
}
