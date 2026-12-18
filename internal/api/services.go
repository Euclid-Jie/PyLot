package api

import "net/http"

// ServiceInfo is the API view of a long-running service managed by PyLot.
type ServiceInfo struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	WorkDir   string `json:"workDir"`
	AutoStart bool   `json:"autoStart"`
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`
	URL       string `json:"url"`
	Running   bool   `json:"running"`
	Status    string `json:"status"`
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
	StoppedAt string `json:"stoppedAt"`
	ExitCode  int    `json:"exitCode"`
	LastError string `json:"lastError"`
}

// ServiceLogEntry is one line buffered from a service's stdout/stderr.
type ServiceLogEntry struct {
	ID        int64  `json:"id"`
	Line      string `json:"line"`
	IsError   bool   `json:"isError"`
	Timestamp string `json:"timestamp"`
}

func (s *Server) listServices(w http.ResponseWriter, r *http.Request) {
	list := s.backend.APIServiceList()
	if list == nil {
		list = []ServiceInfo{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) findService(id int64) *ServiceInfo {
	for _, svc := range s.backend.APIServiceList() {
		if svc.ID == id {
			found := svc
			return &found
		}
	}
	return nil
}

func (s *Server) getService(w http.ResponseWriter, r *http.Request) {
	id, err := pathID64(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	svc := s.findService(id)
	if svc == nil {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}
	writeJSON(w, http.StatusOK, svc)
}

func (s *Server) restartService(w http.ResponseWriter, r *http.Request) {
	s.serviceAction(w, r, s.backend.RestartService)
}

func (s *Server) startService(w http.ResponseWriter, r *http.Request) {
	s.serviceAction(w, r, s.backend.StartService)
}

func (s *Server) stopService(w http.ResponseWriter, r *http.Request) {
	s.serviceAction(w, r, s.backend.StopService)
}

func (s *Server) serviceAction(w http.ResponseWriter, r *http.Request, action func(int64) error) {
	id, err := pathID64(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.findService(id) == nil {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}
	if err := action(id); err != nil {
		writeBackendError(w, err)
		return
	}
	if svc := s.findService(id); svc != nil {
		writeJSON(w, http.StatusOK, svc)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"serviceId": id})
}

func (s *Server) serviceLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID64(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.findService(id) == nil {
		writeError(w, http.StatusNotFound, "service not found")
		return
	}
	logs := s.backend.APIServiceLogs(id)
	if logs == nil {
		logs = []ServiceLogEntry{}
	}
	if limit := queryInt(r, "limit", 0); limit > 0 && len(logs) > limit {
		logs = logs[len(logs)-limit:]
	}
	writeJSON(w, http.StatusOK, logs)
}
