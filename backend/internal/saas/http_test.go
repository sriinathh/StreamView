package saas

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sriinathh/streamview/internal/tenant"
)

type testAuthenticator struct {
	identity tenant.Identity
	err      error
}

func (a testAuthenticator) Authenticate(context.Context, string) (tenant.Identity, error) {
	return a.identity, a.err
}

func TestRequireAuthRejectsMissingSession(t *testing.T) {
	handler := &HTTPHandler{authenticator: testAuthenticator{err: ErrInvalidSession}}
	protected := handler.RequireAuth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler ran without a session")
	}))
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/streams", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.Code)
	}
}

func TestRequireAuthScopesWorkspaceAndRole(t *testing.T) {
	auth := &HTTPHandler{authenticator: testAuthenticator{
		identity: tenant.Identity{UserID: "u-1", WorkspaceID: "w-1", Role: "viewer"},
	}}
	called := false
	protected := auth.RequireAuth(auth.RequireRoles(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if got := tenant.WorkspaceID(r.Context()); got != "w-1" {
			t.Errorf("expected workspace identity w-1, got %q", got)
		}
	}), "owner", "admin", "member"))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/streams", nil)
	request.Header.Set("Authorization", "Bearer access-token")
	protected.ServeHTTP(response, request)

	if called {
		t.Fatal("viewer unexpectedly passed a write-role check")
	}
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", response.Code)
	}
}

func TestRequireAuthReturnsUnavailableForStoreFailure(t *testing.T) {
	handler := &HTTPHandler{authenticator: testAuthenticator{err: errors.New("database unavailable")}}
	protected := handler.RequireAuth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler ran after authentication storage failure")
	}))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/streams", nil)
	request.Header.Set("Authorization", "Bearer access-token")
	protected.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}
}
