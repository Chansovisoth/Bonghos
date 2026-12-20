package auth_test

import (
	"errors"
	"testing"

	"github.com/Chansovisoth/Bonghos/internal/auth"
)

func TestResetPasswordRevokesExistingSessions(t *testing.T) {
	store, userID := passkeyStore(t)
	session, err := store.CreateSession(userID, "127.0.0.1", "password reset test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ValidateSession(session.Token); err != nil {
		t.Fatalf("session should work before reset: %v", err)
	}
	if err := store.ResetPassword(userID, "local test password after reset"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ValidateSession(session.Token); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("old session still works: %v", err)
	}
}
