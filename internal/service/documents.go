package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/pdf"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Renderer — сборка PDF (pdf.Renderer); интерфейс — чтобы сервисы не зависели от процесса Typst.
type Renderer interface {
	Render(ctx context.Context, d pdf.Doc) ([]byte, error)
}

// OrganizerData — реквизиты и логотип организатора в настройке organizer_requisites (FR-RE-7).
type OrganizerData struct {
	Name        string `json:"name"`
	Requisites  string `json:"requisites"`
	LogoImageID *int64 `json:"logo_image_id"`
}

// Documents — общее оформление выгружаемых документов (FR-RE-2, FR-RE-3): шапка с логотипом
// и организатором, логин и время выгрузки. Логотип кешируется по ID картинки: картинка
// после загрузки не меняется, новый логотип — новая картинка.
type Documents struct {
	auth     *Auth
	blobs    BlobStore
	renderer Renderer

	mu   sync.Mutex
	logo struct {
		id   int64
		mime string
		data []byte
	}
}

// NewDocuments создаёт помощника выгрузок.
func NewDocuments(a *Auth, blobs BlobStore, r Renderer) *Documents {
	return &Documents{auth: a, blobs: blobs, renderer: r}
}

// DocPage — шапка документа: название, параметры отчёта (клиент, проект, период) и
// альбомная ориентация для широких таблиц.
type DocPage struct {
	Title     string
	Meta      [][2]string
	Landscape bool
	Warning   string // красная метка на каждой странице, например о правильных ответах (решение 125)
	// Requisites — реквизиты организатора под его названием: в протоколах и сертификатах (FR-RE-7).
	Requisites bool
}

// ExportStamp — кто и когда выгрузил (FR-RE-3); время — в поясе по умолчанию.
type ExportStamp struct {
	Login string
	At    time.Time
	Text  string         // «10.12.2026 14:05 (Asia/Almaty)»
	Loc   *time.Location // пояс времени в документе — по умолчанию из настроек
	Zone  string
}

// Stamp — отметка выгрузки для пользователя p.
func (d *Documents) Stamp(ctx context.Context, p *auth.Principal) ExportStamp {
	now := d.auth.now()
	zone, _ := d.auth.settings.TimeZone(ctx)
	loc, ok := loadZone(zone)
	if !ok {
		loc = time.UTC
	}
	return ExportStamp{Login: p.Login, At: now, Text: now.In(loc).Format("02.01.2006 15:04") + " (" + zone + ")", Loc: loc, Zone: zone}
}

// PDF собирает документ по шаблону: body — данные самого отчёта (в data.json — body).
func (d *Documents) PDF(ctx context.Context, p *auth.Principal, template string, page DocPage, body any) ([]byte, error) {
	if d.renderer == nil {
		return nil, errors.New("pdf: сборка PDF не настроена")
	}
	var org OrganizerData
	if err := repo.GetSetting(ctx, d.auth.pool, repo.OrganizerKey, &org, false); err != nil && !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	stamp := d.Stamp(ctx, p)
	meta := page.Meta
	if meta == nil {
		meta = [][2]string{}
	}
	info := map[string]any{
		"title": page.Title, "meta": meta, "landscape": page.Landscape,
		"login": stamp.Login, "exported_at": stamp.Text, "organizer": nil, "logo": nil,
	}
	if page.Warning != "" {
		info["warning"] = page.Warning
	}
	if name := strings.TrimSpace(org.Name); name != "" {
		info["organizer"] = name
	}
	if req := strings.TrimSpace(org.Requisites); page.Requisites && req != "" {
		info["requisites"] = req
	}
	doc := pdf.Doc{Template: template, Created: stamp.At, Data: map[string]any{"info": info, "body": body}}
	if org.LogoImageID != nil {
		mime, data, err := d.logoData(ctx, *org.LogoImageID)
		if err != nil && !errors.Is(err, repo.ErrNotFound) {
			return nil, err
		}
		if data != nil {
			name := "logo.png"
			if mime == "image/jpeg" {
				name = "logo.jpg"
			}
			info["logo"] = name
			doc.Files = map[string][]byte{name: data}
		}
	}
	return d.renderer.Render(ctx, doc)
}

// logoData — содержимое логотипа из кеша или из базы.
func (d *Documents) logoData(ctx context.Context, id int64) (string, []byte, error) {
	d.mu.Lock()
	if d.logo.id == id {
		mime, data := d.logo.mime, d.logo.data
		d.mu.Unlock()
		return mime, data, nil
	}
	d.mu.Unlock()
	img, err := repo.GetImage(ctx, d.auth.pool, id)
	if err != nil {
		return "", nil, err
	}
	data, err := d.blobs.Get(ctx, d.auth.pool, id)
	if err != nil {
		return "", nil, err
	}
	d.mu.Lock()
	d.logo.id, d.logo.mime, d.logo.data = id, img.Mime, data
	d.mu.Unlock()
	return img.Mime, data, nil
}
