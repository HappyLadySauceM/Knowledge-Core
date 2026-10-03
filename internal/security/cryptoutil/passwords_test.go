package cryptoutil

import "testing"

func TestPasswordHashAndOutboxEncryption(t *testing.T) {
	password := "correct horse battery staple"
	encoded, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(encoded, password)
	if err != nil || !ok {
		t.Fatalf("valid password verification = %v, %v", ok, err)
	}
	ok, err = VerifyPassword(encoded, "incorrect horse battery staple")
	if err != nil || ok {
		t.Fatalf("incorrect password verification = %v, %v", ok, err)
	}
}
