package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/importer"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type importHandlers struct {
	svc *service.Imports
}

type importDTO struct {
	ID            int64      `json:"id"`
	Status        string     `json:"status"`
	Mode          string     `json:"mode"`
	OwnerClientID *int64     `json:"owner_client_id"`
	OwnerName     *string    `json:"owner_name"`
	TopicID       *int64     `json:"topic_id"`
	TopicName     *string    `json:"topic_name"`
	SoftwareID    *int64     `json:"software_id"`
	SoftwareName  *string    `json:"software_name"`
	VersionFromID *int64     `json:"version_from_id"`
	VersionToID   *int64     `json:"version_to_id"`
	FileName      string     `json:"file_name"`
	FileSize      int64      `json:"file_size"`
	CreatedCount  int        `json:"created_count"`
	UpdatedCount  int        `json:"updated_count"`
	SkippedCount  int        `json:"skipped_count"`
	ErrorCount    int        `json:"error_count"`
	UploadedBy    int64      `json:"uploaded_by"`
	UploadedName  string     `json:"uploaded_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
	CommittedAt   *time.Time `json:"committed_at"`
}

func toImport(i repo.Import) importDTO {
	d := importDTO{ID: i.ID, Status: i.Status, Mode: i.Mode, OwnerClientID: i.OwnerClientID, OwnerName: i.OwnerName,
		TopicID: i.TopicID, TopicName: i.TopicName, SoftwareID: i.SoftwareID, SoftwareName: i.SoftwareName,
		VersionFromID: i.VersionFromID, VersionToID: i.VersionToID, FileName: i.FileName, FileSize: i.FileSize,
		CreatedCount: i.Created, UpdatedCount: i.Updated, SkippedCount: i.Skipped, ErrorCount: i.Errors,
		UploadedBy: i.UploadedBy, UploadedName: i.UploadedName, CreatedAt: i.CreatedAt.UTC()}
	if i.CommittedAt != nil {
		t := i.CommittedAt.UTC()
		d.CommittedAt = &t
	}
	return d
}

type importRowDTO struct {
	Line         int                `json:"line"`
	Action       string             `json:"action"`
	QuestionID   *int64             `json:"question_id"`
	Text         string             `json:"text"`
	Type         string             `json:"type"`
	OptionsCount int                `json:"options_count"`
	Problems     []importer.Problem `json:"problems"`
}

type importSummaryDTO struct {
	Create    int `json:"create"`
	Update    int `json:"update"`
	Unchanged int `json:"unchanged"`
	Skip      int `json:"skip"`
	Errors    int `json:"errors"`
	Warnings  int `json:"warnings"`
}

type importPreviewDTO struct {
	importDTO
	Summary      importSummaryDTO   `json:"summary"`
	FileProblems []importer.Problem `json:"file_problems"`
	Rows         []importRowDTO     `json:"rows"`
}

// toPreview — запись импорта с разбором файла; у загруженного или отменённого разбора нет.
func toPreview(pl service.ImportPreview) importPreviewDTO {
	d := importPreviewDTO{importDTO: toImport(pl.Import), FileProblems: orEmpty(pl.FileProblems), Rows: []importRowDTO{},
		Summary: importSummaryDTO{Create: pl.Summary.Create, Update: pl.Summary.Update, Unchanged: pl.Summary.Unchanged, Skip: pl.Summary.Skip,
			Errors: pl.Summary.Errors, Warnings: pl.Summary.Warnings}}
	for _, r := range pl.Rows {
		d.Rows = append(d.Rows, importRowDTO{Line: r.Line, Action: r.Action, QuestionID: r.QuestionID, Text: r.Text, Type: r.Type,
			OptionsCount: r.OptionsCount, Problems: orEmpty(r.Problems)})
	}
	if pl.Import.Status != repo.ImportPreview {
		d.Summary = importSummaryDTO{Create: pl.Import.Created, Update: pl.Import.Updated, Skip: pl.Import.Skipped, Errors: pl.Import.Errors}
	}
	return d
}

func orEmpty(p []importer.Problem) []importer.Problem {
	if p == nil {
		return []importer.Problem{}
	}
	return p
}

// importFormFields — текстовые поля формы загрузки; файл идёт последним.
type importFormFields struct {
	mode, owner, topic, software, from, to string
}

func (f *importFormFields) set(name, value string) bool {
	switch name {
	case "mode":
		f.mode = value
	case "owner_client_id":
		f.owner = value
	case "topic_id":
		f.topic = value
	case "software_id":
		f.software = value
	case "version_from_id":
		f.from = value
	case "version_to_id":
		f.to = value
	default:
		return false
	}
	return true
}

// form разбирает числовые поля; пустое значение — «не задано».
func (f importFormFields) form() (service.ImportForm, error) {
	errs := map[string]string{}
	num := func(field, v string) *int64 {
		if v == "" {
			return nil
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			errs[field] = "invalid"
			return nil
		}
		return &n
	}
	out := service.ImportForm{Mode: f.mode, OwnerClientID: num("owner_client_id", f.owner),
		SoftwareID: num("software_id", f.software), VersionFromID: num("version_from_id", f.from), VersionToID: num("version_to_id", f.to)}
	// Тема обязательна у «добавить новые»; у «обновить существующие» её нет (решение 113) —
	// это проверяет сервис.
	if topic := num("topic_id", f.topic); topic != nil {
		out.TopicID = *topic
	}
	if len(errs) > 0 {
		return out, apierr.FieldErrors(errs)
	}
	return out, nil
}

// upload — POST /imports (FR-IMP-1, FR-IMP-3): поля формы, затем файл `file` последним
// (поле файла читается потоком на диск, поэтому форма должна быть известна до него).
func (h *importHandlers) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxZipBytes+multipartOverhead)
	parts, err := r.MultipartReader()
	if err != nil {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "invalid_multipart"}))
		return
	}
	var fields importFormFields
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			WriteError(w, r, uploadReadError(err))
			return
		}
		if part.FormName() != "file" {
			value, err := io.ReadAll(io.LimitReader(part, 1025))
			if err != nil || len(value) > 1024 || !fields.set(part.FormName(), string(value)) {
				WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "unexpected_field"}))
				return
			}
			continue
		}
		form, err := fields.form()
		if err != nil {
			WriteError(w, r, err)
			return
		}
		preview, err := h.svc.Upload(r.Context(), PrincipalFrom(r.Context()), form, part.FileName(), part)
		if err != nil {
			WriteError(w, r, uploadReadError(err))
			return
		}
		// После файла полей быть не должно.
		if _, err := parts.NextPart(); !errors.Is(err, io.EOF) {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "file_must_be_last"}))
			return
		}
		WriteJSON(w, http.StatusCreated, toPreview(preview))
		return
	}
	WriteError(w, r, apierr.FieldErrors(map[string]string{"file": "required"}))
}

// uploadReadError: тело длиннее предела — отказ по размеру файла, а не «битый запрос».
func uploadReadError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return apierr.ErrImportFile.WithDetails(map[string]any{"code": importer.CodeTooLarge, "max_bytes": importer.MaxZipBytes})
	}
	var ae *apierr.Error
	if errors.As(err, &ae) {
		return err
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "invalid_multipart"})
	}
	return err
}

// list — GET /imports (FR-IMP-7).
func (h *importHandlers) list(w http.ResponseWriter, r *http.Request) {
	limit, err := queryInt(r, "limit", 50, 1, 200)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	offset, err := queryInt(r, "offset", 0, 0, 1_000_000)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), limit, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]importDTO, 0, len(list))
	for _, i := range list {
		items = append(items, toImport(i))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// get — GET /imports/{importId}: запись и, пока не загружено, предпросмотр.
func (h *importHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "importId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	preview, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toPreview(preview))
}

type commitReq struct {
	ExcludedRows []int `json:"excluded_rows"`
}

// commit — POST /imports/{importId}/commit (FR-IMP-6): сохраняет вопросы файла одной транзакцией.
func (h *importHandlers) commit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "importId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req commitReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	res, err := h.svc.Commit(r.Context(), PrincipalFrom(r.Context()), id, req.ExcludedRows)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toImport(res.Import))
}

// cancel — DELETE /imports/{importId}: отмена предпросмотра.
func (h *importHandlers) cancel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "importId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.Cancel(r.Context(), PrincipalFrom(r.Context()), id); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// template — GET /imports/template (FR-IMP-2): шаблон файла с примерами и инструкцией.
func (h *importHandlers) template(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.AllowTemplate(PrincipalFrom(r.Context())); err != nil {
		WriteError(w, r, err)
		return
	}
	data, err := importer.Template()
	if err != nil {
		WriteError(w, r, err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	header.Set("Content-Disposition", `attachment; filename="import-template.xlsx"`)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// export — GET /topics/{topicId}/export: вопросы темы файлом для повторного импорта (FR-IMP-9).
func (h *importHandlers) export(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "topicId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	out, err := h.svc.ExportTopic(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", out.ContentType)
	// mime кодирует кириллицу в filename* (RFC 6266), браузеры сохраняют файл под названием темы.
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": out.FileName}))
	header.Set("Cache-Control", "no-store")
	if err := out.Write(w); err != nil {
		// Заголовки уже отправлены: файл оборвётся, а причина останется в логе.
		logging.FromContext(r.Context()).Error("выгрузка вопросов темы", "topic_id", id, "err", err)
	}
}
