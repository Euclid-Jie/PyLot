package api

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type apiScope string

const (
	scopeRead  apiScope = "read"
	scopeWrite apiScope = "write"
	scopeRun   apiScope = "run"
	scopeAdmin apiScope = "admin"
)

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return ""
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

// validHost blocks DNS rebinding: only loopback Host headers on the listening port are accepted.
func (s *Server) validHost(host string) bool {
	port := s.Port()
	if port == 0 {
		return false
	}
	h, p, err := net.SplitHostPort(strings.TrimSpace(host))
	if err != nil {
		return false
	}
	if p != strconv.Itoa(port) {
		return false
	}
	switch strings.ToLower(h) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

func (s *Server) allowed(sc apiScope, admin bool) bool {
	if sc == scopeAdmin {
		return admin
	}
	return true
}

func (s *Server) require(sc apiScope, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.validHost(r.Host) {
			writeError(w, http.StatusForbidden, "invalid host header")
			return
		}
		token := bearerToken(r)
		s.mu.RLock()
		expected := s.token
		admin := s.admin
		s.mu.RUnlock()
		if token == "" || expected == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized: missing or invalid bearer token")
			return
		}
		if !s.allowed(sc, admin) {
			writeError(w, http.StatusForbidden, "admin scope required: enable delete operations in PyLot settings")
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next(w, r)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		s.backend.RecordAPIAudit(r.Method, r.URL.Path, rec.status)
		if rec.status < http.StatusBadRequest && s.onChange != nil {
			s.onChange(resourceForPath(r.URL.Path))
		}
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusRecorder) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(p []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(p)
}

func resourceForPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/scripts"), strings.HasPrefix(path, "/api/v1/script-lists"):
		return "scripts"
	case strings.HasPrefix(path, "/api/v1/workflows"), strings.HasPrefix(path, "/api/v1/workflow-runs"):
		return "workflows"
	case strings.HasPrefix(path, "/api/v1/schedules"):
		return "schedules"
	case strings.HasPrefix(path, "/api/v1/services"):
		return "services"
	default:
		return "runs"
	}
}
