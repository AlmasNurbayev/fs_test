package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
)

// passwordAlphabet — без похожих знаков: 0/O/o, 1/l/I (FR-CL-7).
const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"

// GeneratePassword создаёт случайный пароль заданной длины (FR-CL-7).
func GeneratePassword(length int) (string, error) {
	if length < 1 {
		length = 1
	}
	max := big.NewInt(int64(len(passwordAlphabet)))
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = passwordAlphabet[n.Int64()]
	}
	return string(b), nil
}

// tokenBytes — 256 бит случайности в токене сессии.
const tokenBytes = 32

// NewSessionToken создаёт случайный токен — сессии для cookie или одноразовой ссылки — и его
// хеш, по которому токен ищут в базе (FR-AU-2, FR-AS-4).
func NewSessionToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken — SHA-256 токена. Медленный хеш не нужен: токен случайный и длинный,
// перебор невозможен, а проверка идёт в каждом запросе.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ValidTokenFormat отсекает заведомо чужие значения cookie до запроса в базу.
func ValidTokenFormat(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil
}
