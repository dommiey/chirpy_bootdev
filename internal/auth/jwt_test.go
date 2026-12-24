package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

const testSecret = "test-secret-key"

// TestMakeAndValidateJWT confirms a token created with MakeJWT can be
// validated with ValidateJWT, and that the user ID survives the round trip.
func TestMakeAndValidateJWT(t *testing.T) {
	userID := uuid.New()

	token, err := MakeJWT(userID, testSecret, time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	gotUserID, err := ValidateJWT(token, testSecret)
	if err != nil {
		t.Fatalf("ValidateJWT returned an error for a valid token: %v", err)
	}

	if gotUserID != userID {
		t.Errorf("expected user ID %v, got %v", userID, gotUserID)
	}
}

// TestValidateJWTRejectsExpiredToken confirms tokens past their expiry are rejected.
func TestValidateJWTRejectsExpiredToken(t *testing.T) {
	userID := uuid.New()

	// a negative duration means the token is already expired when created,
	// so we don't have to sleep to test this
	token, err := MakeJWT(userID, testSecret, -time.Second)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	_, err = ValidateJWT(token, testSecret)
	if err == nil {
		t.Error("expected ValidateJWT to reject an expired token, but it returned no error")
	}
}

// TestValidateJWTRejectsWrongSecret confirms tokens signed with a different
// secret fail validation.
func TestValidateJWTRejectsWrongSecret(t *testing.T) {
	userID := uuid.New()

	token, err := MakeJWT(userID, "correct-secret", time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	_, err = ValidateJWT(token, "wrong-secret")
	if err == nil {
		t.Error("expected ValidateJWT to reject a token signed with a different secret, but it returned no error")
	}
}
