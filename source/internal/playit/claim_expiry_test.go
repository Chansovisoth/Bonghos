package playit

import (
	"testing"
	"time"
)

func TestClaimExpiryExposed(t *testing.T) {
	store := testStore(t)
	config, err := store.BeginClaim(AccountModeAccount, "0123456789", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !config.ClaimPending || config.ClaimExpiresAt == "" {
		t.Fatalf("config = %+v", config)
	}
	expires, err := time.Parse(time.RFC3339, config.ClaimExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if until := time.Until(expires); until < 19*time.Minute || until > 20*time.Minute {
		t.Fatalf("expiry in %v", until)
	}
}
