package bundle

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

const prefix = "gzb1."

type Codec struct{ key [32]byte }

func New(password string) (*Codec, error) {
	if len(password) < 12 {
		return nil, errors.New("SETUP_PASSWORD phải có ít nhất 12 ký tự")
	}
	return &Codec{key: sha256.Sum256([]byte(password))}, nil
}

func (c *Codec) Encode(config domain.BotConfig) (string, error) {
	plaintext, err := json.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("encode config: %w", err)
	}
	block, err := aes.NewCipher(c.key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, []byte(prefix))
	return prefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (c *Codec) Decode(value string) (domain.BotConfig, error) {
	var config domain.BotConfig
	if len(value) <= len(prefix) || value[:len(prefix)] != prefix {
		return config, errors.New("BOT_CONFIG_BUNDLE không đúng định dạng")
	}
	data, err := base64.RawURLEncoding.DecodeString(value[len(prefix):])
	if err != nil {
		return config, errors.New("BOT_CONFIG_BUNDLE không hợp lệ")
	}
	block, _ := aes.NewCipher(c.key[:])
	gcm, _ := cipher.NewGCM(block)
	if len(data) < gcm.NonceSize() {
		return config, errors.New("BOT_CONFIG_BUNDLE bị thiếu dữ liệu")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(prefix))
	if err != nil {
		return config, errors.New("không thể giải mã BOT_CONFIG_BUNDLE; kiểm tra SETUP_PASSWORD")
	}
	if err := json.Unmarshal(plaintext, &config); err != nil {
		return config, errors.New("nội dung BOT_CONFIG_BUNDLE không hợp lệ")
	}
	return config, nil
}
