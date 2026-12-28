package auth

import (
	"net/http"
	"testing"
)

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
