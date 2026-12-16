package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"script-manager/internal/db"
	"script-manager/internal/scheduler"
	"script-manager/internal/workflow"
)

// --- scripts ---

type scriptDTO struct {
	db.Script
	PrivateEnv map[string]string `json:"privateEnv"`
}

func toScriptDTO(s db.Script) scriptDTO {
	return scriptDTO{Script: s, PrivateEnv: redactEnvJSON(s.PrivateEnv)}
}

type scriptPayload struct {
	Name            *string          `json:"name"`
	Description     *string          `json:"description"`
	ListID          *int             `json:"listId"`
	InterpreterPath *string          `json:"interpreterPath"`
	WorkDir         *string          `json:"workDir"`
	ScriptPath      *string          `json:"scriptPath"`
	LaunchMode      *string          `json:"launchMode"`
	FixedArgs       *string          `json:"fixedArgs"`
	PrivateEnv      *json.RawMessage `json:"privateEnv"`
	TimeoutSeconds  *int             `json:"timeoutSeconds"`
}

func parsePrivateEnv(raw json.RawMessage) (map[string]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return map[string]string{}, nil
	}
	if trimmed[0] == '"' {
		var encoded string
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return nil, fmt.Errorf("privateEnv must be a JSON object")
		}
		if strings.TrimSpace(encoded) == "" {
			return map[string]string{}, nil
		}
		var m map[string]string
		if err := json.Unmarshal([]byte(encoded), &m); err != nil {
			return nil, fmt.Errorf("privateEnv must be a JSON object")
		}
		return m, nil
	}
	var m map[string]string
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return nil, fmt.Errorf("privateEnv must be a JSON object")
	}
	return m, nil
}

func (p scriptPayload) applyTo(sc *db.Script) error {
	if p.Name != nil {
		sc.Name = *p.Name
	}
	if p.Description != nil {
		sc.Description = *p.Description
	}
	if p.ListID != nil {
		sc.ListID = *p.ListID
	}
	if p.InterpreterPath != nil {
		sc.InterpreterPath = *p.InterpreterPath
	}
	if p.WorkDir != nil {
		sc.WorkDir = *p.WorkDir
	}
	if p.ScriptPath != nil {
		sc.ScriptPath = *p.ScriptPath
	}
	if p.LaunchMode != nil {
		sc.LaunchMode = *p.LaunchMode
	}
	if p.FixedArgs != nil {
		sc.FixedArgs = *p.FixedArgs
	}
	if p.TimeoutSeconds != nil {
		sc.TimeoutSeconds = *p.TimeoutSeconds
	}
	if p.PrivateEnv != nil {
		incoming, err := parsePrivateEnv(*p.PrivateEnv)
		if err != nil {
			return err
		}
		merged, err := mergeMaskedEnv(sc.PrivateEnv, incoming)
		if err != nil {
			return fmt.Errorf("invalid privateEnv: %w", err)
		}
		sc.PrivateEnv = merged
	}
	return nil
}

func (s *Server) listScripts(w http.ResponseWriter, r *http.Request) {
	scripts, err := s.backend.GetScripts()
	if err != nil {
		writeBackendError(w, err)
		return
	}
	out := make([]scriptDTO, 0, len(scripts))
	for _, sc := range scripts {
		out = append(out, toScriptDTO(sc))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getScript(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc, err := s.backend.GetScript(id)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if sc == nil {
		writeError(w, http.StatusNotFound, "script not found")
		return
	}
	writeJSON(w, http.StatusOK, toScriptDTO(*sc))
}

func (s *Server) createScript(w http.ResponseWriter, r *http.Request) {
	var p scriptPayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := db.Script{LaunchMode: "script"}
	if err := p.applyTo(&sc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(sc.LaunchMode) == "" {
		sc.LaunchMode = "script"
	}
	id, err := s.backend.CreateScript(sc)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	created, err := s.backend.GetScript(id)
	if err != nil || created == nil {
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
		return
	}
	writeJSON(w, http.StatusCreated, toScriptDTO(*created))
}

func (s *Server) patchScript(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.backend.GetScript(id)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "script not found")
		return
	}
	var p scriptPayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := p.applyTo(existing); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(existing.LaunchMode) == "" {
		existing.LaunchMode = "script"
	}
	if err := s.backend.UpdateScript(*existing); err != nil {
		writeBackendError(w, err)
		return
	}
	updated, err := s.backend.GetScript(id)
	if err != nil || updated == nil {
		writeJSON(w, http.StatusOK, toScriptDTO(*existing))
		return
	}
	writeJSON(w, http.StatusOK, toScriptDTO(*updated))
}

func (s *Server) deleteScript(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.DeleteScript(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

type runScriptPayload struct {
	Args string `json:"args"`
}

func (s *Server) runScript(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var p runScriptPayload
	if err := decodeBody(r, &p, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	recordID, err := s.backend.RunScriptAndGetRecord(id, p.Args)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scriptId": id,
		"recordId": recordID,
		"status":   "running",
	})
}

func (s *Server) stopScript(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.StopScript(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scriptId": id, "status": "killed"})
}

type runSummaryDTO struct {
	ID            int        `json:"id"`
	ScriptID      int        `json:"scriptId"`
	StartedAt     time.Time  `json:"startedAt"`
	EndedAt       *time.Time `json:"endedAt"`
	Status        string     `json:"status"`
	IsError       int        `json:"isError"`
	TriggerSource string     `json:"triggerSource"`
	ScheduleID    int        `json:"scheduleId"`
}

func toRunSummary(rec db.RunRecord) runSummaryDTO {
	return runSummaryDTO{
		ID:            rec.ID,
		ScriptID:      rec.ScriptID,
		StartedAt:     rec.StartedAt,
		EndedAt:       rec.EndedAt,
		Status:        rec.Status,
		IsError:       rec.IsError,
		TriggerSource: rec.TriggerSource,
		ScheduleID:    rec.ScheduleID,
	}
}

func (s *Server) scriptRuns(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	records := s.backend.GetTopLevelRunHistory(id)
	out := make([]runSummaryDTO, 0, len(records))
	for _, rec := range records {
		out = append(out, toRunSummary(rec))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 30)
	runs := s.backend.GetRecentRuns(limit)
	if runs == nil {
		runs = []db.RecentRun{}
	}
	writeJSON(w, http.StatusOK, runs)
}

type runDetailDTO struct {
	ID            int               `json:"id"`
	ScriptID      int               `json:"scriptId"`
	StartedAt     time.Time         `json:"startedAt"`
	EndedAt       *time.Time        `json:"endedAt"`
	Status        string            `json:"status"`
	IsError       int               `json:"isError"`
	TriggerSource string            `json:"triggerSource"`
	ScheduleID    int               `json:"scheduleId"`
	LogOutput     string            `json:"logOutput"`
	EnvSnapshot   map[string]string `json:"envSnapshot"`
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rec := s.backend.GetRunDetail(id)
	if rec == nil {
		writeError(w, http.StatusNotFound, "run record not found")
		return
	}
	writeJSON(w, http.StatusOK, runDetailDTO{
		ID:            rec.ID,
		ScriptID:      rec.ScriptID,
		StartedAt:     rec.StartedAt,
		EndedAt:       rec.EndedAt,
		Status:        rec.Status,
		IsError:       rec.IsError,
		TriggerSource: rec.TriggerSource,
		ScheduleID:    rec.ScheduleID,
		LogOutput:     rec.LogOutput,
		EnvSnapshot:   redactEnvJSON(rec.EnvSnapshot),
	})
}

// --- script lists ---

func (s *Server) listScriptLists(w http.ResponseWriter, r *http.Request) {
	lists, err := s.backend.GetScriptLists()
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if lists == nil {
		lists = []db.ScriptList{}
	}
	writeJSON(w, http.StatusOK, lists)
}

type scriptListPayload struct {
	Name string `json:"name"`
}

func (s *Server) createScriptList(w http.ResponseWriter, r *http.Request) {
	var p scriptListPayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	id, err := s.backend.CreateScriptList(name)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": name})
}

// --- workflows ---

type workflowDTO struct {
	ID        int            `json:"id"`
	Name      string         `json:"name"`
	Graph     workflow.Graph `json:"graph"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

func toWorkflowDTO(w db.Workflow) workflowDTO {
	var g workflow.Graph
	_ = json.Unmarshal([]byte(w.Graph), &g)
	return workflowDTO{ID: w.ID, Name: w.Name, Graph: g, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
}

type workflowPayload struct {
	Name  *string          `json:"name"`
	Graph *json.RawMessage `json:"graph"`
}

func parseGraphPayload(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return "", fmt.Errorf("graph is required")
	}
	if trimmed[0] == '"' {
		var encoded string
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return "", fmt.Errorf("graph must be a JSON object")
		}
		return encoded, nil
	}
	var tmp any
	if err := json.Unmarshal(trimmed, &tmp); err != nil {
		return "", fmt.Errorf("invalid graph: %w", err)
	}
	compact, err := json.Marshal(tmp)
	if err != nil {
		return "", fmt.Errorf("invalid graph: %w", err)
	}
	return string(compact), nil
}

func (s *Server) findWorkflow(id int) (*db.Workflow, error) {
	list, err := s.backend.GetWorkflows()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, nil
}

func (s *Server) listWorkflows(w http.ResponseWriter, r *http.Request) {
	list, err := s.backend.GetWorkflows()
	if err != nil {
		writeBackendError(w, err)
		return
	}
	out := make([]workflowDTO, 0, len(list))
	for _, wf := range list {
		out = append(out, toWorkflowDTO(wf))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	wf, err := s.findWorkflow(id)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if wf == nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}
	writeJSON(w, http.StatusOK, toWorkflowDTO(*wf))
}

func (s *Server) createWorkflow(w http.ResponseWriter, r *http.Request) {
	var p workflowPayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := ""
	if p.Name != nil {
		name = strings.TrimSpace(*p.Name)
	}
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if p.Graph == nil {
		writeError(w, http.StatusBadRequest, "graph is required")
		return
	}
	graphStr, err := parseGraphPayload(*p.Graph)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.backend.SaveWorkflow(db.Workflow{Name: name, Graph: graphStr})
	if err != nil {
		writeBackendError(w, err)
		return
	}
	created, err := s.findWorkflow(id)
	if err != nil || created == nil {
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
		return
	}
	writeJSON(w, http.StatusCreated, toWorkflowDTO(*created))
}

func (s *Server) patchWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.findWorkflow(id)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}
	var p workflowPayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := existing.Name
	if p.Name != nil {
		name = strings.TrimSpace(*p.Name)
	}
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	graphStr := existing.Graph
	if p.Graph != nil {
		graphStr, err = parseGraphPayload(*p.Graph)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if _, err := s.backend.SaveWorkflow(db.Workflow{ID: id, Name: name, Graph: graphStr}); err != nil {
		writeBackendError(w, err)
		return
	}
	updated, err := s.findWorkflow(id)
	if err != nil || updated == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "name": name})
		return
	}
	writeJSON(w, http.StatusOK, toWorkflowDTO(*updated))
}

func (s *Server) deleteWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.DeleteWorkflow(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) runWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.RunWorkflow(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflowId": id, "status": "running"})
}

func (s *Server) stopWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.StopWorkflow(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflowId": id, "status": "stopping"})
}

func (s *Server) workflowRuns(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	runs := s.backend.GetWorkflowRuns(id)
	if runs == nil {
		runs = []db.WorkflowRun{}
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) workflowRunNodes(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	nodes, err := s.backend.GetWorkflowRunNodes(id)
	if err != nil {
		writeBackendError(w, err)
		return
	}
	if nodes == nil {
		nodes = []db.WorkflowRunNode{}
	}
	writeJSON(w, http.StatusOK, nodes)
}

// --- schedules ---

type scheduleDTO struct {
	ID           int        `json:"id"`
	ScriptID     int        `json:"scriptId"`
	WorkflowID   int        `json:"workflowId"`
	TargetType   string     `json:"targetType"`
	TargetName   string     `json:"targetName"`
	CronExpr     string     `json:"cronExpr"`
	Enabled      bool       `json:"enabled"`
	NextRun      *time.Time `json:"nextRun,omitempty"`
	UpcomingRuns []string   `json:"upcomingRuns,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (s *Server) scheduleDTOs() []scheduleDTO {
	schedules := s.backend.GetSchedules()
	overview := s.backend.GetScheduleOverview()
	byID := make(map[int]scheduler.ScheduleInfo, len(overview))
	for _, info := range overview {
		byID[info.ScheduleID] = info
	}
	out := make([]scheduleDTO, 0, len(schedules))
	for _, sc := range schedules {
		dto := scheduleDTO{
			ID:        sc.ID,
			ScriptID:  sc.ScriptID,
			CronExpr:  sc.CronExpr,
			Enabled:   sc.Enabled == 1,
			CreatedAt: sc.CreatedAt,
		}
		if sc.ScriptID < 0 {
			dto.WorkflowID = -sc.ScriptID
			dto.TargetType = "workflow"
		} else {
			dto.TargetType = "script"
		}
		if info, ok := byID[sc.ID]; ok {
			dto.TargetName = info.ScriptName
			if info.Enabled && !info.NextRun.IsZero() {
				next := info.NextRun
				dto.NextRun = &next
				dto.UpcomingRuns = info.UpcomingRuns
			}
		}
		out = append(out, dto)
	}
	return out
}

func (s *Server) findScheduleDTO(id int) *scheduleDTO {
	for _, dto := range s.scheduleDTOs() {
		if dto.ID == id {
			found := dto
			return &found
		}
	}
	return nil
}

func (s *Server) listSchedules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.scheduleDTOs())
}

type schedulePayload struct {
	ScriptID   *int    `json:"scriptId"`
	WorkflowID *int    `json:"workflowId"`
	CronExpr   *string `json:"cronExpr"`
	Enabled    *bool   `json:"enabled"`
}

func resolveScheduleTarget(p schedulePayload) (int, error) {
	if p.ScriptID != nil && p.WorkflowID != nil {
		return 0, fmt.Errorf("provide either scriptId or workflowId, not both")
	}
	if p.WorkflowID != nil {
		if *p.WorkflowID <= 0 {
			return 0, fmt.Errorf("workflowId must be positive")
		}
		return -(*p.WorkflowID), nil
	}
	if p.ScriptID != nil {
		if *p.ScriptID == 0 {
			return 0, fmt.Errorf("scriptId must be non-zero")
		}
		return *p.ScriptID, nil
	}
	return 0, fmt.Errorf("scriptId or workflowId is required")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Server) createSchedule(w http.ResponseWriter, r *http.Request) {
	var p schedulePayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	target, err := resolveScheduleTarget(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.CronExpr == nil || strings.TrimSpace(*p.CronExpr) == "" {
		writeError(w, http.StatusBadRequest, "cronExpr is required")
		return
	}
	enabled := true
	if p.Enabled != nil {
		enabled = *p.Enabled
	}
	list := []db.Schedule{{ScriptID: target, CronExpr: *p.CronExpr, Enabled: boolToInt(enabled)}}
	if err := s.backend.SaveSchedules(list); err != nil {
		writeBackendError(w, err)
		return
	}
	if dto := s.findScheduleDTO(list[0].ID); dto != nil {
		writeJSON(w, http.StatusCreated, dto)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": list[0].ID})
}

func (s *Server) patchSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var existing *db.Schedule
	for _, sc := range s.backend.GetSchedules() {
		if sc.ID == id {
			copied := sc
			existing = &copied
			break
		}
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "schedule not found")
		return
	}
	var p schedulePayload
	if err := decodeBody(r, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.ScriptID != nil || p.WorkflowID != nil {
		target, err := resolveScheduleTarget(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.ScriptID = target
	}
	if p.CronExpr != nil {
		existing.CronExpr = *p.CronExpr
	}
	if p.Enabled != nil {
		existing.Enabled = boolToInt(*p.Enabled)
	}
	if err := s.backend.SaveSchedules([]db.Schedule{*existing}); err != nil {
		writeBackendError(w, err)
		return
	}
	if dto := s.findScheduleDTO(id); dto != nil {
		writeJSON(w, http.StatusOK, dto)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.backend.DeleteSchedule(id); err != nil {
		writeBackendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}
