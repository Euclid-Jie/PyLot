package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"

	"script-manager/internal/db"
	"script-manager/internal/scheduler"
	"script-manager/internal/workflow"
)

type fakeBackend struct {
	mu             sync.Mutex
	scripts        map[int]db.Script
	workflows      map[int]db.Workflow
	schedules      []db.Schedule
	records        map[int]db.RunRecord
	audit          []db.APIAuditEntry
	lastRunArgs    string
	nextScriptID   int
	nextWorkflowID int
	nextScheduleID int
	nextRecordID   int
	nextAuditID    int
	lists          []db.ScriptList
	nextListID     int
	services       map[int64]ServiceInfo
	serviceLogs    map[int64][]ServiceLogEntry
	serviceActions []string
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		scripts:        map[int]db.Script{},
		workflows:      map[int]db.Workflow{},
		records:        map[int]db.RunRecord{},
		nextScriptID:   1,
		nextWorkflowID: 1,
		nextScheduleID: 1,
		nextRecordID:   1,
		nextAuditID:    1,
		nextListID:     1,
		services:       map[int64]ServiceInfo{},
		serviceLogs:    map[int64][]ServiceLogEntry{},
	}
}

func (f *fakeBackend) GetScripts() ([]db.Script, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]db.Script, 0, len(f.scripts))
	for _, s := range f.scripts {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeBackend) GetScript(id int) (*db.Script, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.scripts[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	copied := s
	return &copied, nil
}

func (f *fakeBackend) CreateScript(s db.Script) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.TrimSpace(s.Name) == "" {
		return 0, fmt.Errorf("script name is required")
	}
	id := f.nextScriptID
	f.nextScriptID++
	s.ID = id
	f.scripts[id] = s
	return id, nil
}

func (f *fakeBackend) UpdateScript(s db.Script) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.scripts[s.ID]; !ok {
		return sql.ErrNoRows
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("script name is required")
	}
	f.scripts[s.ID] = s
	return nil
}

func (f *fakeBackend) DeleteScript(id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.scripts, id)
	return nil
}

func (f *fakeBackend) RunScriptAndGetRecord(scriptID int, tempArgs string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.scripts[scriptID]; !ok {
		return 0, sql.ErrNoRows
	}
	f.lastRunArgs = tempArgs
	id := f.nextRecordID
	f.nextRecordID++
	f.records[id] = db.RunRecord{ID: id, ScriptID: scriptID, Status: "running"}
	return id, nil
}

func (f *fakeBackend) StopScript(scriptID int) error { return nil }
func (f *fakeBackend) GetRunningScripts() []int      { return []int{} }

func (f *fakeBackend) GetTopLevelRunHistory(scriptID int) []db.RunRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []db.RunRecord
	for _, r := range f.records {
		if r.ScriptID == scriptID {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeBackend) GetRunDetail(recordID int) *db.RunRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.records[recordID]
	if !ok {
		return nil
	}
	return &r
}

func (f *fakeBackend) GetRecentRuns(limit int) []db.RecentRun { return []db.RecentRun{} }

func (f *fakeBackend) GetScriptLists() ([]db.ScriptList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]db.ScriptList{}, f.lists...), nil
}

func (f *fakeBackend) CreateScriptList(name string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextListID
	f.nextListID++
	f.lists = append(f.lists, db.ScriptList{ID: id, Name: name})
	return id, nil
}

func (f *fakeBackend) GetWorkflows() ([]db.Workflow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]db.Workflow, 0, len(f.workflows))
	for _, w := range f.workflows {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeBackend) SaveWorkflow(w db.Workflow) (int, error) {
	var g workflow.Graph
	if err := json.Unmarshal([]byte(w.Graph), &g); err != nil {
		return 0, fmt.Errorf("invalid graph: %w", err)
	}
	if len(g.Nodes) == 0 {
		return 0, fmt.Errorf("workflow requires at least one node")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	nodeIDs := map[string]bool{}
	for _, n := range g.Nodes {
		if n.ID == "" {
			return 0, fmt.Errorf("workflow contains a node without an id")
		}
		if nodeIDs[n.ID] {
			return 0, fmt.Errorf("workflow contains duplicate node id %s", n.ID)
		}
		if _, ok := f.scripts[n.ScriptID]; !ok {
			return 0, fmt.Errorf("workflow node %s references a missing script", n.ID)
		}
		nodeIDs[n.ID] = true
	}
	for _, e := range g.Edges {
		if !nodeIDs[e.Source] || !nodeIDs[e.Target] {
			return 0, fmt.Errorf("workflow edge references missing node")
		}
	}
	if w.ID == 0 {
		w.ID = f.nextWorkflowID
		f.nextWorkflowID++
	}
	f.workflows[w.ID] = w
	return w.ID, nil
}

func (f *fakeBackend) DeleteWorkflow(id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.workflows, id)
	return nil
}

func (f *fakeBackend) RunWorkflow(id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.workflows[id]; !ok {
		return sql.ErrNoRows
	}
	return nil
}

func (f *fakeBackend) StopWorkflow(id int) error               { return nil }
func (f *fakeBackend) GetRunningWorkflows() []int              { return []int{} }
func (f *fakeBackend) GetWorkflowRuns(id int) []db.WorkflowRun { return []db.WorkflowRun{} }
func (f *fakeBackend) GetWorkflowRunNodes(runID int) ([]db.WorkflowRunNode, error) {
	return []db.WorkflowRunNode{}, nil
}

func (f *fakeBackend) GetSchedules() []db.Schedule {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]db.Schedule{}, f.schedules...)
}

func (f *fakeBackend) SaveSchedules(schedules []db.Schedule) error {
	for i := range schedules {
		schedules[i].CronExpr = scheduler.NormalizeCron(schedules[i].CronExpr)
		if err := scheduler.ValidateCron(schedules[i].CronExpr); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range schedules {
		s := schedules[i]
		if s.ID == 0 {
			s.ID = f.nextScheduleID
			f.nextScheduleID++
			schedules[i].ID = s.ID
			f.schedules = append(f.schedules, s)
			continue
		}
		for idx := range f.schedules {
			if f.schedules[idx].ID == s.ID {
				f.schedules[idx] = s
			}
		}
	}
	return nil
}

func (f *fakeBackend) DeleteSchedule(id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.schedules[:0]
	for _, s := range f.schedules {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	f.schedules = kept
	return nil
}

func (f *fakeBackend) GetScheduleOverview() []scheduler.ScheduleInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]scheduler.ScheduleInfo, 0, len(f.schedules))
	for _, s := range f.schedules {
		out = append(out, scheduler.ScheduleInfo{
			ScheduleID: s.ID,
			ScriptID:   s.ScriptID,
			ScriptName: fmt.Sprintf("target-%d", s.ScriptID),
			CronExpr:   s.CronExpr,
			Enabled:    s.Enabled == 1,
		})
	}
	return out
}

func (f *fakeBackend) RecordAPIAudit(method, path string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audit = append(f.audit, db.APIAuditEntry{ID: f.nextAuditID, Method: method, Path: path, Status: status})
	f.nextAuditID++
}

func (f *fakeBackend) GetAPIAudit(limit int) []db.APIAuditEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]db.APIAuditEntry{}, f.audit...)
}

func (f *fakeBackend) APIServiceList() []ServiceInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]ServiceInfo, 0, len(f.services))
	for _, svc := range f.services {
		out = append(out, svc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (f *fakeBackend) APIServiceLogs(id int64) []ServiceLogEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ServiceLogEntry{}, f.serviceLogs[id]...)
}

func (f *fakeBackend) recordServiceAction(action string, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.services[id]; !ok {
		return sql.ErrNoRows
	}
	f.serviceActions = append(f.serviceActions, action)
	return nil
}

func (f *fakeBackend) RestartService(id int64) error { return f.recordServiceAction("restart", id) }
func (f *fakeBackend) StartService(id int64) error   { return f.recordServiceAction("start", id) }
func (f *fakeBackend) StopService(id int64) error    { return f.recordServiceAction("stop", id) }

type testServer struct {
	backend *fakeBackend
	srv     *Server
	base    string
	port    int
}

func startTestServer(t *testing.T, backend *fakeBackend, token string, admin bool) *testServer {
	t.Helper()
	srv := NewServer(backend, Options{Token: token, Admin: admin})
	port, err := srv.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return &testServer{
		backend: backend,
		srv:     srv,
		base:    fmt.Sprintf("http://127.0.0.1:%d", port),
		port:    port,
	}
}

func (ts *testServer) request(t *testing.T, method, path, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ts.base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, raw
}

func TestRequiresBearerTokenAndHostCheck(t *testing.T) {
	backend := newFakeBackend()
	ts := startTestServer(t, backend, "secret-token", false)

	resp, _ := ts.request(t, http.MethodGet, "/api/v1/health", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", resp.StatusCode)
	}
	resp, _ = ts.request(t, http.MethodGet, "/api/v1/health", "wrong", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", resp.StatusCode)
	}
	resp, body := ts.request(t, http.MethodGet, "/api/v1/health", "secret-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid token status = %d, want 200 (%s)", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected CORS header %q", got)
	}
	var health map[string]any
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("health response is not JSON: %v (%s)", err, body)
	}
	if version, _ := health["version"].(string); version == "" {
		t.Fatalf("health response missing version: %s", body)
	}

	// DNS rebinding style Host header must be rejected even with a valid token.
	req, err := http.NewRequest(http.MethodGet, ts.base+"/api/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Host = fmt.Sprintf("evil.example:%d", ts.port)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("spoofed host status = %d, want 403", resp2.StatusCode)
	}
}

func TestDeleteRequiresAdminScope(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "demo"}
	ts := startTestServer(t, backend, "tok", false)

	resp, _ := ts.request(t, http.MethodDelete, "/api/v1/scripts/1", "tok", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("delete without admin status = %d, want 403", resp.StatusCode)
	}
	if _, ok := backend.scripts[1]; !ok {
		t.Fatal("script deleted despite missing admin scope")
	}

	adminTS := startTestServer(t, backend, "tok", true)
	resp, _ = adminTS.request(t, http.MethodDelete, "/api/v1/scripts/1", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete with admin status = %d, want 200", resp.StatusCode)
	}
	if _, ok := backend.scripts[1]; ok {
		t.Fatal("script not deleted with admin scope")
	}
}

func TestScriptPrivateEnvIsRedactedAndMaskPreserving(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "demo", PrivateEnv: `{"API_KEY":"topsecret"}`}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodGet, "/api/v1/scripts/1", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get script status = %d (%s)", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "topsecret") {
		t.Fatalf("response leaked secret: %s", body)
	}
	var dto struct {
		PrivateEnv map[string]string `json:"privateEnv"`
	}
	if err := json.Unmarshal(body, &dto); err != nil {
		t.Fatal(err)
	}
	if dto.PrivateEnv["API_KEY"] != RedactedPlaceholder {
		t.Fatalf("privateEnv = %v, want masked API_KEY", dto.PrivateEnv)
	}

	// Echoing the placeholder preserves the stored secret; new keys are stored as given.
	resp, body = ts.request(t, http.MethodPatch, "/api/v1/scripts/1", "tok", map[string]any{
		"description": "updated",
		"privateEnv":  map[string]string{"API_KEY": RedactedPlaceholder, "NEW_KEY": "fresh"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch script status = %d (%s)", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "topsecret") {
		t.Fatalf("patch response leaked secret: %s", body)
	}
	stored := backend.scripts[1].PrivateEnv
	if !strings.Contains(stored, "topsecret") || !strings.Contains(stored, "fresh") {
		t.Fatalf("stored privateEnv = %s, want preserved secret and new key", stored)
	}
	if backend.scripts[1].Description != "updated" {
		t.Fatalf("description not updated: %q", backend.scripts[1].Description)
	}
}

func TestRunDetailRedactsEnvSnapshot(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "demo"}
	backend.records[7] = db.RunRecord{
		ID: 7, ScriptID: 1, Status: "success", LogOutput: "hello log",
		EnvSnapshot: `{"DB_PASSWORD":"hunter2"}`,
	}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodGet, "/api/v1/runs/7", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get run status = %d (%s)", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "hunter2") {
		t.Fatalf("run detail leaked env secret: %s", body)
	}
	var dto struct {
		LogOutput   string            `json:"logOutput"`
		EnvSnapshot map[string]string `json:"envSnapshot"`
	}
	if err := json.Unmarshal(body, &dto); err != nil {
		t.Fatal(err)
	}
	if dto.LogOutput != "hello log" {
		t.Fatalf("logOutput = %q", dto.LogOutput)
	}
	if dto.EnvSnapshot["DB_PASSWORD"] != RedactedPlaceholder {
		t.Fatalf("envSnapshot = %v, want masked", dto.EnvSnapshot)
	}
}

func TestScriptRunReturnsRecordID(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[3] = db.Script{ID: 3, Name: "demo"}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodPost, "/api/v1/scripts/3/run", "tok", map[string]any{"args": "--fast"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("run status = %d (%s)", resp.StatusCode, body)
	}
	var out struct {
		RecordID int `json:"recordId"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.RecordID == 0 || backend.lastRunArgs != "--fast" {
		t.Fatalf("recordId=%d args=%q", out.RecordID, backend.lastRunArgs)
	}

	resp, _ = ts.request(t, http.MethodPost, "/api/v1/scripts/999/run", "tok", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing script run status = %d, want 404", resp.StatusCode)
	}
}

func TestScheduleCreatePatchAndScope(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "demo"}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodPost, "/api/v1/schedules", "tok", map[string]any{
		"scriptId": 1, "cronExpr": "0 9 * * 1-5",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create schedule status = %d (%s)", resp.StatusCode, body)
	}
	var created scheduleDTO
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || !created.Enabled || created.TargetType != "script" || created.CronExpr != "0 9 * * 1-5" {
		t.Fatalf("unexpected created schedule: %+v", created)
	}

	resp, body = ts.request(t, http.MethodPatch, fmt.Sprintf("/api/v1/schedules/%d", created.ID), "tok", map[string]any{
		"cronExpr": "30 8 * * *", "enabled": false,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch schedule status = %d (%s)", resp.StatusCode, body)
	}
	var patched scheduleDTO
	if err := json.Unmarshal(body, &patched); err != nil {
		t.Fatal(err)
	}
	if patched.CronExpr != "30 8 * * *" || patched.Enabled {
		t.Fatalf("unexpected patched schedule: %+v", patched)
	}

	// Workflow schedules are stored with negative script_id.
	resp, body = ts.request(t, http.MethodPost, "/api/v1/schedules", "tok", map[string]any{
		"workflowId": 5, "cronExpr": "0 10 * * *",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create workflow schedule status = %d (%s)", resp.StatusCode, body)
	}
	var wfSched scheduleDTO
	if err := json.Unmarshal(body, &wfSched); err != nil {
		t.Fatal(err)
	}
	if wfSched.ScriptID != -5 || wfSched.WorkflowID != 5 || wfSched.TargetType != "workflow" {
		t.Fatalf("unexpected workflow schedule: %+v", wfSched)
	}

	// Validation errors surface as 400.
	resp, _ = ts.request(t, http.MethodPost, "/api/v1/schedules", "tok", map[string]any{
		"scriptId": 1, "cronExpr": "bad cron",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid cron status = %d, want 400", resp.StatusCode)
	}
	resp, _ = ts.request(t, http.MethodPost, "/api/v1/schedules", "tok", map[string]any{
		"scriptId": 1, "workflowId": 2, "cronExpr": "0 9 * * *",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("conflicting target status = %d, want 400", resp.StatusCode)
	}

	// Delete requires admin.
	resp, _ = ts.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/schedules/%d", created.ID), "tok", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin delete status = %d, want 403", resp.StatusCode)
	}
}

func TestWorkflowGraphRoundTrip(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "step"}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodPost, "/api/v1/workflows", "tok", map[string]any{
		"name": "pipeline",
		"graph": map[string]any{
			"nodes": []map[string]any{{"id": "n1", "scriptId": 1, "x": 0, "y": 0}},
			"edges": []map[string]any{},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create workflow status = %d (%s)", resp.StatusCode, body)
	}
	var wf workflowDTO
	if err := json.Unmarshal(body, &wf); err != nil {
		t.Fatal(err)
	}
	if wf.ID == 0 || wf.Name != "pipeline" || len(wf.Graph.Nodes) != 1 || wf.Graph.Nodes[0].ScriptID != 1 {
		t.Fatalf("unexpected workflow: %+v", wf)
	}
	if strings.Contains(string(body), `"graph":"{`) {
		t.Fatalf("graph should be serialized as an object, got %s", body)
	}

	// Invalid graph (missing script) must be rejected.
	resp, _ = ts.request(t, http.MethodPost, "/api/v1/workflows", "tok", map[string]any{
		"name": "broken",
		"graph": map[string]any{
			"nodes": []map[string]any{{"id": "n1", "scriptId": 42, "x": 0, "y": 0}},
			"edges": []map[string]any{},
		},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid workflow status = %d, want 400", resp.StatusCode)
	}
}

func TestServiceListLogsAndRestart(t *testing.T) {
	backend := newFakeBackend()
	backend.services[2] = ServiceInfo{ID: 2, Name: "local-api", Command: "python -m app", Port: 8080, Protocol: "http", URL: "http://127.0.0.1:8080", Running: true, Status: "running", PID: 4321}
	backend.serviceLogs[2] = []ServiceLogEntry{
		{ID: 1, Line: "boot", Timestamp: "10:00:00"},
		{ID: 2, Line: "warn", IsError: true, Timestamp: "10:00:01"},
		{ID: 3, Line: "ready", Timestamp: "10:00:02"},
	}
	ts := startTestServer(t, backend, "tok", false)

	resp, body := ts.request(t, http.MethodGet, "/api/v1/services", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list services status = %d (%s)", resp.StatusCode, body)
	}
	var list []ServiceInfo
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "local-api" || !list[0].Running || list[0].PID != 4321 {
		t.Fatalf("unexpected services: %+v", list)
	}

	resp, body = ts.request(t, http.MethodGet, "/api/v1/services/2", "tok", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "local-api") {
		t.Fatalf("get service status = %d (%s)", resp.StatusCode, body)
	}
	resp, _ = ts.request(t, http.MethodGet, "/api/v1/services/9", "tok", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing service status = %d, want 404", resp.StatusCode)
	}

	resp, body = ts.request(t, http.MethodGet, "/api/v1/services/2/logs?limit=2", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("service logs status = %d (%s)", resp.StatusCode, body)
	}
	var logs []ServiceLogEntry
	if err := json.Unmarshal(body, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 || logs[0].Line != "warn" || logs[1].Line != "ready" {
		t.Fatalf("unexpected tailed logs: %+v", logs)
	}

	resp, body = ts.request(t, http.MethodGet, "/api/v1/services/2/logs", "tok", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("full service logs status = %d (%s)", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &logs); err != nil || len(logs) != 3 {
		t.Fatalf("full service logs = %s", body)
	}

	resp, _ = ts.request(t, http.MethodGet, "/api/v1/services/9/logs", "tok", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing service logs status = %d, want 404", resp.StatusCode)
	}

	for _, action := range []string{"restart", "start", "stop"} {
		resp, body = ts.request(t, http.MethodPost, fmt.Sprintf("/api/v1/services/2/%s", action), "tok", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s service status = %d (%s)", action, resp.StatusCode, body)
		}
		if !strings.Contains(string(body), "local-api") {
			t.Fatalf("%s service response missing service info: %s", action, body)
		}
	}
	if strings.Join(backend.serviceActions, ",") != "restart,start,stop" {
		t.Fatalf("service actions = %v", backend.serviceActions)
	}

	resp, _ = ts.request(t, http.MethodPost, "/api/v1/services/9/restart", "tok", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("restart missing service status = %d, want 404", resp.StatusCode)
	}

	// Restart is a mutating run-scoped call and must be audited.
	foundAudit := false
	for _, entry := range backend.audit {
		if entry.Method == http.MethodPost && entry.Path == "/api/v1/services/2/restart" && entry.Status == http.StatusOK {
			foundAudit = true
		}
	}
	if !foundAudit {
		t.Fatalf("restart not audited: %+v", backend.audit)
	}
}

func TestMutatingRequestsAreAudited(t *testing.T) {
	backend := newFakeBackend()
	backend.scripts[1] = db.Script{ID: 1, Name: "demo"}
	ts := startTestServer(t, backend, "tok", false)

	// Reads are not audited.
	ts.request(t, http.MethodGet, "/api/v1/scripts", "tok", nil)
	if len(backend.audit) != 0 {
		t.Fatalf("GET should not be audited: %+v", backend.audit)
	}

	// Successful writes are audited with status 200.
	ts.request(t, http.MethodPatch, "/api/v1/scripts/1", "tok", map[string]any{"description": "x"})
	if len(backend.audit) != 1 || backend.audit[0].Method != http.MethodPatch || backend.audit[0].Status != http.StatusOK {
		t.Fatalf("unexpected audit entries: %+v", backend.audit)
	}

	// Failed writes are audited with their error status.
	ts.request(t, http.MethodPost, "/api/v1/scripts", "tok", map[string]any{"name": ""})
	if len(backend.audit) != 2 || backend.audit[1].Status != http.StatusBadRequest {
		t.Fatalf("failed write not audited correctly: %+v", backend.audit)
	}
}
