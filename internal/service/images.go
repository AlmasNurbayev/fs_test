package service

import (
	"context"
	"crypto/sha256"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// BlobStore — хранилище содержимого картинок (решение 41). Сейчас — repo.PGBlobs.
type BlobStore interface {
	Put(ctx context.Context, q db.DBTX, imageID int64, data []byte) error
	Get(ctx context.Context, q db.DBTX, imageID int64) ([]byte, error)
}

// Images — картинки вопросов (FR-IMG-1, FR-IMG-3, FR-IMG-4). Доступны тем же, кто ведёт банк
// вопросов (questions.manage), в пределах области видимости (FR-ROLE-2); выдача тестируемому в рамках попытки — отдельная (FR-IMG-9).
type Images struct {
	auth  *Auth
	blobs BlobStore
}

// NewImages создаёт сервис картинок.
func NewImages(a *Auth, blobs BlobStore) *Images { return &Images{auth: a, blobs: blobs} }

func (s *Images) allow(p *auth.Principal) error {
	if !p.Can(auth.PermQuestionsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// Limits — пределы картинки из настроек (FR-IMG-3).
func (s *Images) Limits(ctx context.Context, p *auth.Principal) (ImageLimits, error) {
	if err := s.allow(p); err != nil {
		return ImageLimits{}, err
	}
	return s.auth.settings.ImageLimits(ctx)
}

// fileLimit — отказ по пределу: код поля file и сам предел в details.
func fileLimit(code, name string, limit int) error {
	return apierr.ErrValidation.WithDetails(map[string]any{
		"fields": map[string]string{"file": code}, name: limit,
	})
}

// Upload сохраняет картинку владельца (nil — библиотека). Тот же файл у того же владельца
// повторно не сохраняется: возвращается имеющаяся запись и created = false.
func (s *Images) Upload(ctx context.Context, p *auth.Principal, owner *int64, data []byte) (img repo.Image, created bool, err error) {
	limits, err := s.Limits(ctx, p)
	if err != nil {
		return img, false, err
	}
	if !canSeeOwner(p, owner) {
		return img, false, apierr.ErrNotFound
	}
	img, code := inspectImage(limits, data)
	switch code {
	case imageTooLarge:
		return img, false, fileLimit(code, "max_bytes", limits.MaxBytes)
	case imageSideTooLarge:
		return img, false, fileLimit(code, "max_side", limits.MaxSide)
	case imageNotImage:
		return img, false, apierr.FieldErrors(map[string]string{"file": code})
	}
	img.OwnerClientID = owner
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		// У клиента в архиве материал не заводят (FR-ARC-1).
		if owner != nil {
			if err := lockActiveClient(ctx, tx, *owner); err != nil {
				return err
			}
		}
		img, created, err = storeImage(ctx, tx, s.blobs, img, data, p.UserID)
		return err
	})
	return img, created, err
}

// Коды отказа по картинке (FR-IMG-3, FR-IMG-4): те же в ответе API и в предпросмотре импорта.
const (
	imageTooLarge     = "too_large"
	imageNotImage     = "not_image"
	imageSideTooLarge = "side_too_large"
)

// inspectImage проверяет файл по настройкам: размер, тип по содержимому, стороны. Возвращает
// описание картинки (без владельца) и код отказа, пустой — если файл годится.
func inspectImage(limits ImageLimits, data []byte) (repo.Image, string) {
	if len(data) > limits.MaxBytes {
		return repo.Image{}, imageTooLarge
	}
	mime, width, height, ok := sniffImage(data)
	if !ok {
		return repo.Image{}, imageNotImage
	}
	if max(width, height) > limits.MaxSide {
		return repo.Image{}, imageSideTooLarge
	}
	sum := sha256.Sum256(data)
	return repo.Image{Mime: mime, SizeBytes: len(data), Width: width, Height: height, SHA256: sum[:]}, ""
}

// storeImage сохраняет картинку внутри транзакции вызывающего; тот же файл у того же владельца
// повторно не сохраняется (created = false).
func storeImage(ctx context.Context, tx pgx.Tx, blobs BlobStore, img repo.Image, data []byte, by int64) (repo.Image, bool, error) {
	var created bool
	var err error
	if img.ID, created, err = repo.InsertImage(ctx, tx, img, by); err != nil || !created {
		return img, created, err
	}
	return img, true, blobs.Put(ctx, tx, img.ID, data)
}

// Get — сведения о картинке.
func (s *Images) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Image, error) {
	if err := s.allow(p); err != nil {
		return repo.Image{}, err
	}
	img, err := repo.GetImage(ctx, s.auth.pool, id)
	if err != nil {
		return img, notFound(err)
	}
	if !canSeeOwner(p, img.OwnerClientID) {
		return repo.Image{}, apierr.ErrNotFound
	}
	return img, nil
}

// Data — содержимое картинки.
func (s *Images) Data(ctx context.Context, p *auth.Principal, id int64) ([]byte, error) {
	if _, err := s.Get(ctx, p, id); err != nil {
		return nil, err
	}
	data, err := s.blobs.Get(ctx, s.auth.pool, id)
	return data, notFound(err)
}
