package infrastructure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"strings"
)

type Credentials struct {
	aead  cipher.AEAD
	keyID string
}

func NewCredentials(encoded string) (*Credentials, error) {
	key, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(key) != 32 {
		return nil, domain.ErrInvalid
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, domain.ErrInvalid
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	// The key identifier is derived from the deployment key so Open can tell a key
	// rotation mismatch apart from damaged ciphertext.
	// 密钥标识由部署密钥派生，使 Open 能区分密钥轮换不匹配与密文损坏。
	sum := sha256.Sum256(append([]byte("knowledge-core-model-key-id\x00"), key...))
	return &Credentials{aead, hex.EncodeToString(sum[:8])}, nil
}
func credentialAAD(org, id string) []byte {
	return []byte("knowledge-core-model-key-v1\x00" + org + "\x00" + id)
}
func (c *Credentials) Seal(org, id, value string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, e := rand.Read(nonce); e != nil {
		return "", domain.ErrUnavailable
	}
	encrypted := c.aead.Seal(nonce, nonce, []byte(value), credentialAAD(org, id))
	return "v2." + c.keyID + "." + base64.RawStdEncoding.EncodeToString(encrypted), nil
}
func (c *Credentials) Open(org, id, value string) (string, error) {
	version, rest, ok := strings.Cut(value, ".")
	if version != "v2" || !ok {
		return "", domain.ErrUnavailable
	}
	tag, body, ok := strings.Cut(rest, ".")
	if !ok || tag != c.keyID {
		// A mismatching stored key id marks a deployment key rotation.
		// 存储的密钥标识不匹配表示部署密钥已轮换。
		return "", domain.ErrUnavailable
	}
	data, e := base64.RawStdEncoding.DecodeString(body)
	if e != nil || len(data) < c.aead.NonceSize()+c.aead.Overhead() {
		return "", domain.ErrUnavailable
	}
	n := c.aead.NonceSize()
	plain, e := c.aead.Open(nil, data[:n], data[n:], credentialAAD(org, id))
	if e != nil {
		return "", domain.ErrUnavailable
	}
	return string(plain), nil
}
