package auth

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/store"
)

type fakeBearerStore struct {
	keys   map[string]*store.APIKeyRecord
	tokens map[string]*store.OAuthToken
	user   *domain.User
}

func (f *fakeBearerStore) GetAPIKeyByHash(_ context.Context, hash string) (*store.APIKeyRecord, error) {
	if k, ok := f.keys[hash]; ok {
		return k, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakeBearerStore) TouchAPIKey(context.Context, string, time.Time) error { return nil }

func (f *fakeBearerStore) GetOAuthToken(_ context.Context, hash string) (*store.OAuthToken, error) {
	if t, ok := f.tokens[hash]; ok {
		return t, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakeBearerStore) GetUser(context.Context, string) (*domain.User, error) { return f.user, nil }

func TestAPIKeysOnlyRefusesOAuthTokens(t *testing.T) {
	apiKey, accessToken := APIKeyPrefix+"key", AccessTokenPrefix+"tok"
	st := &fakeBearerStore{
		keys:   map[string]*store.APIKeyRecord{HashToken(apiKey): {APIKey: domain.APIKey{ID: "k1", UserID: "u1"}}},
		tokens: map[string]*store.OAuthToken{HashToken(accessToken): {Kind: store.TokenAccess, ClientID: "c1", UserID: "u1", ExpiresAt: time.Now().Add(time.Hour)}},
		user:   &domain.User{ID: "u1"},
	}
	b := NewBearer(st)
	authn := b.APIKeysOnly()

	r := httptest.NewRequest("GET", "/api/v1/keys", nil)
	if u, err := authn.Authenticate(r); u != nil || err != nil {
		t.Fatalf("no token should be anonymous, got %v %v", u, err)
	}

	r = httptest.NewRequest("GET", "/api/v1/keys", nil)
	r.Header.Set("Authorization", "Bearer "+apiKey)
	if u, err := authn.Authenticate(r); err != nil || u == nil || u.ID != "u1" {
		t.Fatalf("API key should authenticate, got %v %v", u, err)
	}

	r = httptest.NewRequest("GET", "/api/v1/keys", nil)
	r.Header.Set("Authorization", "Bearer "+accessToken)
	if u, err := authn.Authenticate(r); u != nil || !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("OAuth access token must be refused outside /mcp, got %v %v", u, err)
	}
	if cred, err := b.Verify(context.Background(), accessToken); err != nil || cred.ClientID != "c1" {
		t.Fatalf("Verify, used by /mcp, must still accept the access token: %v %v", cred, err)
	}
}
