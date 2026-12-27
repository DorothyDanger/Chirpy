package auth

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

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

func TestMakeJWTAndValidateJWT(t *testing.T) {
	userID := uuid.New()
	tokenSecret := "test-secret"

	token, err := MakeJWT(userID, tokenSecret, time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() returned an error: %v", err)
	}

	gotUserID, err := ValidateJWT(token, tokenSecret)
	if err != nil {
		t.Fatalf("ValidateJWT() returned an error: %v", err)
	}
	if gotUserID != userID {
		t.Fatalf("ValidateJWT() returned user ID %s; want %s", gotUserID, userID)
	}
}

func TestValidateJWTRejectsWrongSecret(t *testing.T) {
	userID := uuid.New()
	token, err := MakeJWT(userID, "correct-secret", time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() returned an error: %v", err)
	}

	if _, err := ValidateJWT(token, "wrong-secret"); err == nil {
		t.Fatal("ValidateJWT() accepted a token signed with a different secret")
	}
}

func TestValidateJWTRejectsExpiredToken(t *testing.T) {
	token, err := MakeJWT(uuid.New(), "test-secret", -time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() returned an error: %v", err)
	}

	if _, err := ValidateJWT(token, "test-secret"); err == nil {
		t.Fatal("ValidateJWT() accepted an expired token")
	}
}

// Took this from Boot.Dev to make sure my test cases were good enough.
func TestValidateJWT(t *testing.T) {
	userID := uuid.New()
	validToken, _ := MakeJWT(userID, "secret", time.Hour)

	tests := []struct {
		name        string
		tokenString string
		tokenSecret string
		wantUserID  uuid.UUID
		wantErr     bool
	}{
		{
			name:        "Valid token",
			tokenString: validToken,
			tokenSecret: "secret",
			wantUserID:  userID,
			wantErr:     false,
		},
		{
			name:        "Invalid token",
			tokenString: "invalid.token.string",
			tokenSecret: "secret",
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Wrong secret",
			tokenString: validToken,
			tokenSecret: "wrong_secret",
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotUserID, err := ValidateJWT(tt.tokenString, tt.tokenSecret)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateJWT() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if gotUserID != tt.wantUserID {
				t.Errorf("ValidateJWT() gotUserID = %v, want %v", gotUserID, tt.wantUserID)
			}
		})
	}
}

func TestGetBearerTokenTrue(t *testing.T) {
	header := http.Header{}
	header.Add("Authorization", "Bearer TOKEN")

	testingToken, err := GetBearerToken(header)

	if err != nil {
		t.Fatalf("Error encountered in test: %s", err)
	}
	if testingToken != "TOKEN" {
		t.Logf("Expected: %s\n", "TOKEN")
		t.Logf("Given: %s\n", testingToken)
		t.Fatalf("Did not get Bearer token.")
	}
}

func TestGetBearerTokenFalse(t *testing.T) {
	header := http.Header{}
	header.Add("Authorization", "Bearer TOKEN")

	_, err := GetBearerToken(header)

	if err != fmt.Errorf("error getting authorization token") {
		t.Logf("Expected: %s\n", fmt.Errorf("error getting authorization token"))
		t.Logf("Given: %s\n", err)
		t.Fatalf("Did not get Bearer token.")
	}
}
