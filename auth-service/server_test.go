package main

import (
	"context"
	"testing"

	authv1 "github.com/koz/filevault/gen/auth/v1"
	"github.com/koz/filevault/internal/token"
)

func TestEmailValidation(t *testing.T) {
	cases := map[string]bool{
		"a@b.co":            true,
		"kair@example.com":  true,
		"no-at-sign.com":    false,
		"missing@domain":    false,
		"@nolocal.com":      false,
		"spaces in@x.com":   false,
		"":                  false,
	}
	for input, want := range cases {
		if got := emailRe.MatchString(input); got != want {
			t.Errorf("emailRe(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestValidateToken_RoundTrip(t *testing.T) {
	tm := token.NewManager("test-secret", 1)
	s := NewServer(nil, tm) // ValidateToken does not touch the DB

	signed, err := tm.Issue("user-123", "kair@example.com")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	resp, err := s.ValidateToken(context.Background(), &authv1.ValidateTokenRequest{Token: signed})
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}
	if !resp.GetValid() {
		t.Fatal("expected token to be valid")
	}
	if resp.GetUserId() != "user-123" {
		t.Errorf("user id = %q, want user-123", resp.GetUserId())
	}
	if resp.GetEmail() != "kair@example.com" {
		t.Errorf("email = %q, want kair@example.com", resp.GetEmail())
	}
}

func TestValidateToken_RejectsGarbage(t *testing.T) {
	s := NewServer(nil, token.NewManager("test-secret", 1))
	resp, err := s.ValidateToken(context.Background(), &authv1.ValidateTokenRequest{Token: "not-a-jwt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.GetValid() {
		t.Fatal("expected garbage token to be invalid")
	}
}

func TestValidateToken_RejectsWrongSecret(t *testing.T) {
	signer := token.NewManager("secret-A", 1)
	verifier := NewServer(nil, token.NewManager("secret-B", 1))

	signed, _ := signer.Issue("u1", "x@y.z")
	resp, _ := verifier.ValidateToken(context.Background(), &authv1.ValidateTokenRequest{Token: signed})
	if resp.GetValid() {
		t.Fatal("token signed with a different secret must be rejected")
	}
}

func TestIsUniqueViolation(t *testing.T) {
	if isUniqueViolation(nil) {
		t.Error("nil error is not a unique violation")
	}
	if !isUniqueViolation(errString("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)")) {
		t.Error("expected 23505 to be detected as a unique violation")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
