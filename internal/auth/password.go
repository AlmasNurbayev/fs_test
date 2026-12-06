// Package auth — доменная логика входа: пароли, токены сессий, срок действия сессии,
// задержка после неудачных входов, роли и матрица прав. Не зависит от HTTP и БД.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Параметры argon2id (FR-AU-1) — рекомендация OWASP: 19 МиБ памяти, 2 прохода, 1 поток.
// Параметры записываются в сам хеш, поэтому их можно менять без пересчёта старых паролей.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16
)

// MaxPasswordLength ограничивает длину пароля, чтобы хеширование не стало способом нагрузить сервер.
const MaxPasswordLength = 256

var (
	ErrPasswordTooShort = errors.New("пароль короче минимальной длины")
	ErrPasswordTooLong  = errors.New("пароль длиннее допустимого")
	errBadHash          = errors.New("неизвестный формат хеша пароля")
)

// ValidatePassword проверяет пароль по политике FR-AU-1: только длина, без требований к составу.
func ValidatePassword(password string, minLen int) error {
	n := len([]rune(password))
	switch {
	case n < minLen:
		return ErrPasswordTooShort
	case len(password) > MaxPasswordLength:
		return ErrPasswordTooLong
	}
	return nil
}

// HashPassword возвращает хеш argon2id в формате PHC:
// $argon2id$v=19$m=19456,t=2,p=1$<соль>$<хеш>.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword сравнивает пароль с хешем за постоянное время.
func VerifyPassword(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var (
		mem     uint32
		time    uint32
		threads uint8
	)
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &time, &threads); err != nil {
		return false, errBadHash
	}
	// Ограничения на случай испорченного значения в базе.
	if mem == 0 || mem > 1<<20 || time == 0 || time > 16 || threads == 0 {
		return false, errBadHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 || len(want) > 128 {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, time, mem, threads, uint32(len(want))) //nolint:gosec // G115: длина ограничена выше
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash — хеш, с которым сравнивается пароль, когда пользователя нет или у него нет пароля:
// время ответа не выдаёт, существует ли логин (FR-AU-4).
var dummyHash = func() string {
	h, err := HashPassword("dummy-password-for-timing")
	if err != nil {
		panic(err)
	}
	return h
}()

// BurnPasswordCheck тратит столько же времени, сколько проверка настоящего пароля.
func BurnPasswordCheck(password string) {
	_, _ = VerifyPassword(dummyHash, password)
}
