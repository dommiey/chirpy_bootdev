package auth

import (
	"net/http"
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

// TestGetBearerTokenExtractsToken confirms the token is pulled correctly
// from a well-formed "Authorization: Bearer <token>" header, including
// when there is extra whitespace around the token.
func TestGetBearerTokenExtractsToken(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "standard bearer header",
			value: "Bearer my-secret-jwt",
			want:  "my-secret-jwt",
		},
		{
			name:  "extra whitespace between prefix and token",
			value: "Bearer    my-secret-jwt",
			want:  "my-secret-jwt",
		},
		{
			name:  "trailing whitespace after token",
			value: "Bearer my-secret-jwt  ",
			want:  "my-secret-jwt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := http.Header{}
			headers.Set("Authorization", tt.value)

			got, err := GetBearerToken(headers)
			if err != nil {
				t.Fatalf("GetBearerToken returned an unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected token %q, got %q", tt.want, got)
			}
		})
	}
}

// TestGetBearerTokenRejectsMissingHeader confirms an error is returned
// when the Authorization header is not present at all.
func TestGetBearerTokenRejectsMissingHeader(t *testing.T) {
	headers := http.Header{}

	_, err := GetBearerToken(headers)
	if err == nil {
		t.Error("expected GetBearerToken to reject a missing Authorization header, but it returned no error")
	}
}

// TestGetBearerTokenRejectsMalformedHeaders confirms headers that don't
// follow the "Bearer <token>" format are rejected instead of being
// treated as a valid token.
func TestGetBearerTokenRejectsMalformedHeaders(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{
			name:  "no bearer prefix",
			value: "my-secret-jwt",
		},
		{
			name:  "wrong prefix case",
			value: "bearer my-secret-jwt",
		},
		{
			name:  "bearer prefix with no token",
			value: "Bearer ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := http.Header{}
			headers.Set("Authorization", tt.value)

			_, err := GetBearerToken(headers)
			if err == nil {
				t.Errorf("expected GetBearerToken to reject header %q, but it returned no error", tt.value)
			}
		})
	}
}
