// Package api implements the loopback-only HTTP API that lets pylot-cli (and
// other local AI agents driving it) create scripts, workflows and schedules,
// trigger runs and read logs. It reuses the desktop app's own methods so the
// in-memory scheduler, running task state and UI events stay consistent.
package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"script-manager/internal/db"
	"script-manager/internal/scheduler"
	"script-manager/internal/version"
)

// Backend is the subset of the App methods exposed over HTTP.
type Backend interface {
	GetScripts() ([]db.Script, error)
	GetScript(id int) (*db.Script, error)
	CreateScript(s db.Script) (int, error)
	UpdateScript(s db.Script) error
	DeleteScript(id int) error
	RunScriptAndGetRecord(scriptID int, tempArgs string) (int, error)
	StopScript(scriptID int) error
	GetRunningScripts() []int
	GetTopLevelRunHistory(scriptID int) []db.RunRecord
	GetRunDetail(recordID int) *db.RunRecord
	GetRecentRuns(limit int) []db.RecentRun
	GetScriptLists() ([]db.ScriptList, error)
	CreateScriptList(name string) (int, error)

	GetWorkflows() ([]db.Workflow, error)
	SaveWorkflow(w db.Workflow) (int, error)
	DeleteWorkflow(id int) error
	RunWorkflow(id int) error
	StopWorkflow(id int) error
	GetRunningWorkflows() []int
	GetWorkflowRuns(id int) []db.WorkflowRun
	GetWorkflowRunNodes(runID int) ([]db.WorkflowRunNode, error)

	GetSchedules() []db.Schedule
	SaveSchedules(schedules []db.Schedule) error
	DeleteSchedule(id int) error
	GetScheduleOverview() []scheduler.ScheduleInfo

	APIServiceList() []ServiceInfo
	APIServiceLogs(id int64) []ServiceLogEntry
	RestartService(id int64) error
	StartService(id int64) error
	StopService(id int64) error

	RecordAPIAudit(method, path string, status int)
	GetAPIAudit(limit int) []db.APIAuditEntry
}

type Options struct {
	Token    string
	Admin    bool
	OnChange func(resource string)
}

type Server struct {
	backend  Backend
	onChange func(resource string)

	mu    sync.RWMutex
	token string
	admin bool

	httpMu   sync.Mutex
	port     int
	httpSrv  *http.Server
	listener net.Listener
}

func NewServer(backend Backend, opts Options) *Server {
	return &Server{
		backend:  backend,
		onChange: opts.OnChange,
		token:    opts.Token,
		admin:    opts.Admin,
	}
}

func (s *Server) UpdateAuth(token string, admin bool) {
	s.mu.Lock()
	s.token = token
	s.admin = admin
	s.mu.Unlock()
}

func (s *Server) Port() int {
	s.httpMu.Lock()
	defer s.httpMu.Unlock()
	return s.port
}

func (s *Server) IsAdmin() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.admin
}

// Start binds 127.0.0.1:port (falling back to a random port when occupied) and
// serves until Stop is called. It returns the actual listening port.
func (s *Server) Start(port int) (int, error) {
	s.httpMu.Lock()
	defer s.httpMu.Unlock()
	if s.httpSrv != nil {
		return s.port, nil
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil && port != 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return 0, err
	}
	s.listener = ln
	s.port = ln.Addr().(*net.TCPAddr).Port
	s.httpSrv = &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func(srv *http.Server, l net.Listener) {
		_ = srv.Serve(l)
	}(s.httpSrv, ln)
	return s.port, nil
}

func (s *Server) Stop() {
	s.httpMu.Lock()
	srv := s.httpSrv
	ln := s.listener
	s.httpSrv = nil
	s.listener = nil
	s.port = 0
	s.httpMu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.require(scopeRead, s.handleHealth))

	mux.HandleFunc("GET /api/v1/scripts", s.require(scopeRead, s.listScripts))
	mux.HandleFunc("POST /api/v1/scripts", s.require(scopeWrite, s.createScript))
	mux.HandleFunc("GET /api/v1/scripts/{id}", s.require(scopeRead, s.getScript))
	mux.HandleFunc("PATCH /api/v1/scripts/{id}", s.require(scopeWrite, s.patchScript))
	mux.HandleFunc("DELETE /api/v1/scripts/{id}", s.require(scopeAdmin, s.deleteScript))
	mux.HandleFunc("POST /api/v1/scripts/{id}/run", s.require(scopeRun, s.runScript))
	mux.HandleFunc("POST /api/v1/scripts/{id}/stop", s.require(scopeRun, s.stopScript))
	mux.HandleFunc("GET /api/v1/scripts/{id}/runs", s.require(scopeRead, s.scriptRuns))

	mux.HandleFunc("GET /api/v1/runs", s.require(scopeRead, s.listRuns))
	mux.HandleFunc("GET /api/v1/runs/{id}", s.require(scopeRead, s.getRun))

	mux.HandleFunc("GET /api/v1/script-lists", s.require(scopeRead, s.listScriptLists))
	mux.HandleFunc("POST /api/v1/script-lists", s.require(scopeWrite, s.createScriptList))

	mux.HandleFunc("GET /api/v1/workflows", s.require(scopeRead, s.listWorkflows))
	mux.HandleFunc("POST /api/v1/workflows", s.require(scopeWrite, s.createWorkflow))
	mux.HandleFunc("GET /api/v1/workflows/{id}", s.require(scopeRead, s.getWorkflow))
	mux.HandleFunc("PATCH /api/v1/workflows/{id}", s.require(scopeWrite, s.patchWorkflow))
	mux.HandleFunc("DELETE /api/v1/workflows/{id}", s.require(scopeAdmin, s.deleteWorkflow))
	mux.HandleFunc("POST /api/v1/workflows/{id}/run", s.require(scopeRun, s.runWorkflow))
	mux.HandleFunc("POST /api/v1/workflows/{id}/stop", s.require(scopeRun, s.stopWorkflow))
	mux.HandleFunc("GET /api/v1/workflows/{id}/runs", s.require(scopeRead, s.workflowRuns))
	mux.HandleFunc("GET /api/v1/workflow-runs/{id}/nodes", s.require(scopeRead, s.workflowRunNodes))

	mux.HandleFunc("GET /api/v1/schedules", s.require(scopeRead, s.listSchedules))
	mux.HandleFunc("POST /api/v1/schedules", s.require(scopeWrite, s.createSchedule))
	mux.HandleFunc("PATCH /api/v1/schedules/{id}", s.require(scopeWrite, s.patchSchedule))
	mux.HandleFunc("DELETE /api/v1/schedules/{id}", s.require(scopeAdmin, s.deleteSchedule))

	mux.HandleFunc("GET /api/v1/services", s.require(scopeRead, s.listServices))
	mux.HandleFunc("GET /api/v1/services/{id}", s.require(scopeRead, s.getService))
	mux.HandleFunc("GET /api/v1/services/{id}/logs", s.require(scopeRead, s.serviceLogs))
	mux.HandleFunc("POST /api/v1/services/{id}/restart", s.require(scopeRun, s.restartService))
	mux.HandleFunc("POST /api/v1/services/{id}/start", s.require(scopeRun, s.startService))
	mux.HandleFunc("POST /api/v1/services/{id}/stop", s.require(scopeRun, s.stopService))

	mux.HandleFunc("GET /api/v1/running", s.require(scopeRead, s.handleRunning))
	mux.HandleFunc("GET /api/v1/audit", s.require(scopeRead, s.handleAudit))
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	admin := s.admin
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"app":     "PyLot",
		"version": version.Version,
		"pid":     os.Getpid(),
		"admin":   admin,
		"time":    time.Now(),
	})
}

func (s *Server) handleRunning(w http.ResponseWriter, r *http.Request) {
	scripts := s.backend.GetRunningScripts()
	if scripts == nil {
		scripts = []int{}
	}
	workflows := s.backend.GetRunningWorkflows()
	if workflows == nil {
		workflows = []int{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scripts":   scripts,
		"workflows": workflows,
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50)
	writeJSON(w, http.StatusOK, s.backend.GetAPIAudit(limit))
}

// --- shared helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		_, _ = w.Write([]byte("{}"))
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeBackendError(w http.ResponseWriter, err error) {
	writeError(w, statusForError(err), err.Error())
}

func statusForError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, os.ErrNotExist) {
		return http.StatusNotFound
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not found"), strings.Contains(msg, "no rows"):
		return http.StatusNotFound
	case strings.Contains(msg, "already running"), strings.Contains(msg, "not running"), strings.Contains(msg, "is used by"),
		strings.Contains(msg, "unique constraint"):
		return http.StatusConflict
	case strings.Contains(msg, "required"),
		strings.Contains(msg, "invalid"),
		strings.Contains(msg, "must "),
		strings.Contains(msg, "cannot "),
		strings.Contains(msg, "repeats"),
		strings.Contains(msg, "duplicate"),
		strings.Contains(msg, "cycle"),
		strings.Contains(msg, "references a missing"),
		strings.Contains(msg, "references"),
		strings.Contains(msg, "no schedules"):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

const maxBodyBytes = 1 << 20

// decodeBody parses a JSON request body into dst, rejecting unknown fields.
// An empty body is accepted when allowEmpty is true.
func decodeBody(r *http.Request, dst any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("request body is required")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	if len(body) > maxBodyBytes {
		return fmt.Errorf("request body too large")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("request body is required")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func pathID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func pathID64(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func queryInt(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}
