package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// KeyPrefix 标识由 Buding-Harness 签发的外部访问密钥。
	KeyPrefix = "bh_"

	randIDSize  = 16
	payloadSize = 8 + 8 + randIDSize // start_at(8) + end_at(8) + rand_id(16) = 32 bytes
)

var (
	ErrInvalidKey     = errors.New("invalid api key")
	ErrKeyNotYetValid = errors.New("api key is not yet valid")
	ErrKeyExpired     = errors.New("api key has expired")
)

// KeyClaims 表示从加密 API Key 中解密出的载荷信息。
type KeyClaims struct {
	ID      string // hex(rand_id)，32 位十六进制字符串，与 api_keys 表主键一致
	StartAt int64  // 生效时间（Unix 秒，0 表示立即生效）
	EndAt   int64  // 失效时间（Unix 秒，0 表示永不过期）
}

// CheckTime 校验当前时间是否落在 Key 的有效时间窗内。
func (c KeyClaims) CheckTime(now time.Time) error {
	ts := now.Unix()
	if c.StartAt > 0 && ts < c.StartAt {
		return ErrKeyNotYetValid
	}
	if c.EndAt > 0 && ts > c.EndAt {
		return ErrKeyExpired
	}
	return nil
}

// KeyCodec 基于 AES-256-GCM 实现自包含 API Key 的加密生成与解密解析。
type KeyCodec struct {
	aead cipher.AEAD
}

// NewKeyCodec 使用配置中的任意非空 secret 派生 32 字节 AES-256 密钥并构造编解码器。
func NewKeyCodec(secret string) (*KeyCodec, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("auth secret cannot be empty")
	}
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm aead: %w", err)
	}
	return &KeyCodec{aead: aead}, nil
}

// Generate 将 startAt、endAt 与 16 字节随机串打包加密为防篡改的外部访问 Key。
func (c *KeyCodec) Generate(startAt, endAt int64) (string, KeyClaims, error) {
	if startAt < 0 || endAt < 0 {
		return "", KeyClaims{}, errors.New("start_at and end_at must be non-negative")
	}
	if startAt > 0 && endAt > 0 && endAt <= startAt {
		return "", KeyClaims{}, errors.New("end_at must be greater than start_at")
	}

	var plain [payloadSize]byte
	binary.BigEndian.PutUint64(plain[0:8], uint64(startAt))
	binary.BigEndian.PutUint64(plain[8:16], uint64(endAt))
	if _, err := io.ReadFull(rand.Reader, plain[16:payloadSize]); err != nil {
		return "", KeyClaims{}, fmt.Errorf("generate random id: %w", err)
	}

	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", KeyClaims{}, fmt.Errorf("generate gcm nonce: %w", err)
	}

	sealed := c.aead.Seal(nonce, nonce, plain[:], nil)
	rawKey := KeyPrefix + base64.RawURLEncoding.EncodeToString(sealed)

	claims := KeyClaims{
		ID:      hex.EncodeToString(plain[16:payloadSize]),
		StartAt: startAt,
		EndAt:   endAt,
	}
	return rawKey, claims, nil
}

// Parse 解密并校验外部访问 Key，还原出随机串 ID、开始时间与结束时间。
func (c *KeyCodec) Parse(rawKey string) (KeyClaims, error) {
	rawKey = strings.TrimSpace(rawKey)
	if !strings.HasPrefix(rawKey, KeyPrefix) {
		return KeyClaims{}, ErrInvalidKey
	}

	sealed, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(rawKey, KeyPrefix))
	if err != nil {
		return KeyClaims{}, ErrInvalidKey
	}

	nonceSize := c.aead.NonceSize()
	if len(sealed) < nonceSize+payloadSize+c.aead.Overhead() {
		return KeyClaims{}, ErrInvalidKey
	}

	nonce, ciphertext := sealed[:nonceSize], sealed[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil || len(plain) != payloadSize {
		return KeyClaims{}, ErrInvalidKey
	}

	return KeyClaims{
		ID:      hex.EncodeToString(plain[16:payloadSize]),
		StartAt: int64(binary.BigEndian.Uint64(plain[0:8])),
		EndAt:   int64(binary.BigEndian.Uint64(plain[8:16])),
	}, nil
}

// MaskPrefix 截取 Key 的前缀用于列表展示，避免泄露完整密文。
func MaskPrefix(rawKey string) string {
	const visibleLen = 12
	if len(rawKey) <= visibleLen {
		return rawKey
	}
	return rawKey[:visibleLen] + "..."
}
