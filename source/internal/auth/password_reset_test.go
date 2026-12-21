package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/go-webauthn/webauthn/webauthn"
)

func TestResetPasswordRevokesExistingSessions(t *testing.T) {
	store, userID := passkeyStore(t)
	user, err := store.UserByID(userID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.CreateSession(user, "127.0.0.1", "password reset test")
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

func TestFullCredentialReset(t *testing.T) {
	s, _ := passkeyStore(t)
	oldKey, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	const oldPass = "old password fixture"
	const newPass = "new password fixture"
	u, oldCodes, err := s.CreateUser("second", oldPass, oldKey, authorization.RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.CreateSession(u, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	invite, err := s.CreateInvitation(u.ID, authorization.RoleViewer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	credential := &webauthn.Credential{ID: []byte("fixture"), PublicKey: []byte("test")}
	if _, err = s.AddSessionPasskey(u.ID, "localhost", "local", credential, session.Token); err != nil {
		t.Fatal(err)
	}
	key, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ResetCredentials(u, newPass, key, "invalid"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatal(err)
	}
	if _, err = s.ValidateSession(session.Token); err != nil {
		t.Fatal(err)
	}
	// Force a late failure and check that all previous factors survive.
	if _, err = s.DB.Exec("CREATE TRIGGER reject_reset BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	code, _ := auth.TOTPCode(key, time.Now())
	if _, err = s.ResetCredentials(u, newPass, key, code); err == nil {
		t.Fatal("partial reset")
	}
	if _, err = s.DB.Exec("DROP TRIGGER reject_reset"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Login(u.Username, oldPass, oldCodes[0], "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ValidateSession(session.Token); err != nil {
		t.Fatal(err)
	}
	if keys, err := s.ListPasskeys(u.ID); err != nil || len(keys) != 1 {
		t.Fatal(err)
	}
	if _, _, err = s.CheckInvitation(invite.Token); err != nil {
		t.Fatal(err)
	}
	code, _ = auth.TOTPCode(key, time.Now())
	codes, err := s.ResetCredentials(u, newPass, key, code)
	if err != nil || len(codes) != 8 {
		t.Fatal(err)
	}
	if _, err = s.ValidateSession(session.Token); err == nil {
		t.Fatal("surviving session")
	}
	if _, err = s.CreateSession(u, "127.0.0.1", "stale"); err == nil {
		t.Fatal("stale login issued session")
	}
	if _, err = s.AddSessionPasskey(u.ID, "localhost", "delayed", credential, session.Token); err == nil {
		t.Fatal("stale registration")
	}
	if err = s.ChangePassword(u.ID, session.Token, oldPass); err == nil {
		t.Fatal("stale password change")
	}
	if _, err = s.ReplaceRecoveryCodes(u.ID, session.Token); err == nil {
		t.Fatal("stale regeneration")
	}
	if keys, err := s.ListPasskeys(u.ID); err != nil || len(keys) != 0 {
		t.Fatal(err)
	}
	if _, _, err = s.CheckInvitation(invite.Token); err == nil {
		t.Fatal("surviving invitation")
	}
	if secret, err := s.TOTPSecretFor(u.ID); err != nil || secret != key {
		t.Fatal("wrong authenticator")
	}
	for _, tc := range [][2]string{{newPass, oldCodes[1]}, {oldPass, codes[0]}, {newPass, code}} {
		if _, err = s.Login(u.Username, tc[0], tc[1], "127.0.0.1"); err == nil {
			t.Fatal("stale credentials accepted")
		}
	}
	updated, err := s.Login(u.Username, newPass, codes[0], "127.0.0.1")
	if err != nil || updated.Role != u.Role {
		t.Fatal(err)
	}
	if _, err = s.CreateSession(updated, "127.0.0.1", "new"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.DB.QueryRow("SELECT count(*) FROM audit_log WHERE action='account_credentials_reset' AND target='second' AND detail=''").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
