package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientEnvOverrideAndAuthHeader(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if gotAuth != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	t.Setenv("PYLOT_API_URL", srv.URL)
	t.Setenv("PYLOT_API_TOKEN", "test-token")

	c, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.do("GET", "/api/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer test-token" || gotPath != "/api/v1/health" {
		t.Fatalf("auth=%q path=%q", gotAuth, gotPath)
	}
	var resp map[string]bool
	if err := json.Unmarshal(raw, &resp); err != nil || !resp["ok"] {
		t.Fatalf("unexpected response: %s", raw)
	}
}

func TestClientSurfacesAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"admin scope required"}`))
	}))
	defer srv.Close()

	t.Setenv("PYLOT_API_URL", srv.URL)
	t.Setenv("PYLOT_API_TOKEN", "test-token")

	c, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.do("DELETE", "/api/v1/scripts/1", nil)
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected apiError, got %v", err)
	}
	if apiErr.Status != http.StatusForbidden || !strings.Contains(apiErr.Error(), "admin scope required") {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
}

func TestNewClientWithoutRuntimeFile(t *testing.T) {
	t.Setenv("PYLOT_API_URL", "")
	t.Setenv("PYLOT_API_TOKEN", "")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if _, err := newClient(); err == nil {
		t.Fatal("expected error when runtime file is missing")
	}
}
