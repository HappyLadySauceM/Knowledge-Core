// Package cryptoutil provides shared identifiers and authenticated encryption primitives.
// Package cryptoutil 提供共享标识符与认证加密基础能力。
package cryptoutil

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

type Crypto struct{ key []byte }

// NewCrypto creates the AES-256-GCM service using a copy of the supplied key.
// NewCrypto 使用所给密钥的副本创建 AES-256-GCM 服务。
func NewCrypto(key []byte) *Crypto { return &Crypto{key: append([]byte(nil), key...)} }

// NewID generates a cryptographically random RFC 4122 UUIDv4.
// NewID 生成密码学随机 RFC 4122 UUIDv4。
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	raw := hex.EncodeToString(b[:])
	return raw[:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:], nil
}

// Seal encrypts a short-lived email credential with authenticated associated data.
// Seal 使用带认证关联数据的方式加密短期邮件凭证。
func (c *Crypto) Seal(value string) (string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := aead.Seal(nonce, nonce, []byte(value), []byte("knowledge-core-email-outbox-v1"))
	return base64.RawStdEncoding.EncodeToString(ciphertext), nil
}

// Open decrypts an outbox credential and verifies its authentication tag.
// Open 解密发件箱凭证并验证认证标签。
func (c *Crypto) Open(value string) (string, error) {
	ciphertext, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(ciphertext) < aead.NonceSize() {
		return "", fmt.Errorf("encrypted mail payload is malformed")
	}
	nonce, payload := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, payload, []byte("knowledge-core-email-outbox-v1"))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
