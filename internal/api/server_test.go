package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtectedRoutesRejectMissingToken(t *testing.T) {
	h := New(nil, "test-token", "http://localhost:5173")
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/nodes"},
		{http.MethodGet, "/api/v1/nodes/node-1"},
		{http.MethodPatch, "/api/v1/nodes/node-1"},
		{http.MethodDelete, "/api/v1/nodes/node-1"},
		{http.MethodPost, "/api/v1/nodes"},
		{http.MethodGet, "/api/v1/summary"},
		{http.MethodPut, "/api/v1/settings"},
		{http.MethodGet, "/api/v1/events"},
		{http.MethodGet, "/api/v1/tunnels"},
		{http.MethodPost, "/api/v1/tunnels"},
		{http.MethodPatch, "/api/v1/tunnels/00000000-0000-0000-0000-000000000001"},
		{http.MethodDelete, "/api/v1/tunnels/00000000-0000-0000-0000-000000000001"},
		{http.MethodPost, "/api/v1/agent/heartbeat"},
		{http.MethodGet, "/api/v1/agent/commands?node_id=node-1"},
		{http.MethodPost, "/api/v1/agent/commands/1/ack?node_id=node-1"},
		{http.MethodPost, "/api/v1/nodes/node-1/commands"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestHealthRouteIsRegistered(t *testing.T) {
	h := New(nil, "test-token", "http://localhost:5173")
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	// Health requires a database; a nil database is intentionally not invoked here.
	// Verify route dispatch only through the method-not-allowed response.
	req.Method = http.MethodPut
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
