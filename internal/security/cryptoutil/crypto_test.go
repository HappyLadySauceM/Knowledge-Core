package cryptoutil

import "testing"

// TestOutboxEncryptionAuthenticatesPayload verifies encrypted mail credentials resist tampering.
// TestOutboxEncryptionAuthenticatesPayload 验证加密邮件凭证能够识别篡改。
func TestOutboxEncryptionAuthenticatesPayload(t *testing.T) {
	crypto := NewCrypto(make([]byte, 32))
	sealed, err := crypto.Seal("one-time-secret")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := crypto.Open(sealed)
	if err != nil || opened != "one-time-secret" {
		t.Fatalf("Open() = %q, %v", opened, err)
	}
	if _, err := crypto.Open(sealed + "x"); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

// TestNewIDReturnsUUIDv4 verifies generated identifiers use canonical UUIDv4 format.
// TestNewIDReturnsUUIDv4 验证生成的标识符合标准 UUIDv4 格式。
func TestNewIDReturnsUUIDv4(t *testing.T) {
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 36 || id[14] != '4' || (id[19] != '8' && id[19] != '9' && id[19] != 'a' && id[19] != 'b') {
		t.Fatalf("identifier is not UUIDv4: %q", id)
	}
}
