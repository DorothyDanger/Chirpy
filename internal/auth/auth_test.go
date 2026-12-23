package auth

import "testing"

func TestHashPasswordAndCheckPasswordHash(t *testing.T) {
	password := "correct horse battery staple"

	storedHash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() returned an error: %v", err)
	}
	if storedHash == password {
		t.Fatal("HashPassword() returned the plaintext password")
	}

	matches, err := CheckPasswordHash(password, storedHash)
	if err != nil {
		t.Fatalf("CheckPasswordHash() returned an error: %v", err)
	}
	if !matches {
		t.Fatal("CheckPasswordHash() did not match the password used to create the hash")
	}
}

func TestCheckPasswordHashRejectsWrongPassword(t *testing.T) {
	storedHash, err := HashPassword("correct password")
	if err != nil {
		t.Fatalf("HashPassword() returned an error: %v", err)
	}

	matches, err := CheckPasswordHash("wrong password", storedHash)
	if err != nil {
		t.Fatalf("CheckPasswordHash() returned an error: %v", err)
	}
	if matches {
		t.Fatal("CheckPasswordHash() matched a different password")
	}
}
