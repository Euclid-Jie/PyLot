package main

import "script-manager/internal/api"

// APIServiceList adapts the App service list to the API DTOs.
func (a *App) APIServiceList() []api.ServiceInfo {
	list := a.ListServices()
	out := make([]api.ServiceInfo, 0, len(list))
	for _, s := range list {
		out = append(out, api.ServiceInfo{
			ID:        s.ID,
			Name:      s.Name,
			Command:   s.Command,
			WorkDir:   s.WorkDir,
			AutoStart: s.AutoStart,
			Port:      s.Port,
			Protocol:  s.Protocol,
			URL:       s.URL,
			Running:   s.Running,
			Status:    s.Status,
			PID:       s.PID,
			StartedAt: s.StartedAt,
			StoppedAt: s.StoppedAt,
			ExitCode:  s.ExitCode,
			LastError: s.LastError,
		})
	}
	return out
}

// APIServiceLogs adapts the App service log buffer to the API DTOs.
func (a *App) APIServiceLogs(id int64) []api.ServiceLogEntry {
	logs := a.GetServiceLogs(id)
	out := make([]api.ServiceLogEntry, 0, len(logs))
	for _, l := range logs {
		out = append(out, api.ServiceLogEntry{
			ID:        l.ID,
			Line:      l.Line,
			IsError:   l.IsError,
			Timestamp: l.Timestamp,
		})
	}
	return out
}
