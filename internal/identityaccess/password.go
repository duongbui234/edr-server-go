package identityaccess

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// ErrInvalidPassword báo mật khẩu không đạt giới hạn độ dài hoặc không phải UTF-8.
var ErrInvalidPassword = errors.New("mật khẩu phải có từ 12 đến 256 ký tự UTF-8")

// Tham số Argon2id của 06.23. Chuỗi lưu đủ tham số để nhận diện profile khi kiểm.
const (
	passwordMin    = 12
	passwordMax    = 256
	argonMemory    = 19456 // KiB RAM cho mỗi phép băm.
	argonTime      = 2     // Số vòng lặp.
	argonThreads   = 1     // Số luồng của một phép băm.
	argonSaltBytes = 16
	argonHashBytes = 32
	argonProfile   = "$argon2id$v=19$m=19456,t=2,p=1$"
)

// HashPassword băm mật khẩu người dùng theo Argon2id và sinh salt riêng.
// Trả chuỗi lưu vào iam_users hoặc ErrInvalidPassword nếu đầu vào sai.
func HashPassword(password []byte) (string, error) {
	if !utf8.Valid(password) {
		return "", ErrInvalidPassword
	}
	length := utf8.RuneCount(password)
	if length < passwordMin || length > passwordMax {
		return "", ErrInvalidPassword
	}
	salt := make([]byte, argonSaltBytes)
	rand.Read(salt)
	hash := argon2.IDKey(password, salt, argonTime, argonMemory, argonThreads, argonHashBytes)
	b64 := base64.RawStdEncoding
	return argonProfile + b64.EncodeToString(salt) + "$" + b64.EncodeToString(hash), nil
}

// VerifyPassword kiểm password nhập với encoded đọc từ DB. Trả false nếu
// khác hoặc chuỗi lưu sai profile, salt hay hash; không lấy chi phí băm từ DB.
func VerifyPassword(password []byte, encoded string) bool {
	body, ok := strings.CutPrefix(encoded, argonProfile)
	if !ok || len(password) > passwordMax*utf8.UTFMax {
		return false
	}
	saltText, hashText, ok := strings.Cut(body, "$")
	b64 := base64.RawStdEncoding.Strict()
	if !ok || len(saltText) != b64.EncodedLen(argonSaltBytes) || len(hashText) != b64.EncodedLen(argonHashBytes) {
		return false
	}
	salt, saltErr := b64.DecodeString(saltText)
	hash, hashErr := b64.DecodeString(hashText)
	if saltErr != nil || hashErr != nil || len(salt) != argonSaltBytes || len(hash) != argonHashBytes {
		return false
	}
	actual := argon2.IDKey(password, salt, argonTime, argonMemory, argonThreads, argonHashBytes)
	return subtle.ConstantTimeCompare(actual, hash) == 1
}
