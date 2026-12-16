package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"script-manager/internal/api"
	"script-manager/internal/apiconfig"
	"script-manager/internal/db"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// APIConfig describes the local HTTP API used by pylot-cli.
type APIConfig struct {
	Enabled     bool   `json:"enabled"`
	Port        int    `json:"port"`
	Token       string `json:"token"`
	Admin       bool   `json:"admin"`
	Running     bool   `json:"running"`
	ActivePort  int    `json:"activePort"`
	TokenFile   string `json:"tokenFile"`
	RuntimeFile string `json:"runtimeFile"`
	DataDir     string `json:"dataDir"`
}

func (a *App) readStoredAPIConfig() (enabled bool, port int, token string, admin bool) {
	if db.DB == nil {
		return false, apiconfig.DefaultPort, "", false
	}
	var e, p, ad int
	var t string
	err := db.DB.QueryRow(
		`SELECT COALESCE(api_enabled,0),COALESCE(api_port,?),COALESCE(api_token,''),COALESCE(api_admin,0) FROM global_config WHERE id=1`,
		apiconfig.DefaultPort,
	).Scan(&e, &p, &t, &ad)
	if err != nil {
		return false, apiconfig.DefaultPort, "", false
	}
	if p < 0 || p > 65535 {
		p = apiconfig.DefaultPort
	}
	return e == 1, p, strings.TrimSpace(t), ad == 1
}

func (a *App) GetAPIConfig() APIConfig {
	enabled, port, token, admin := a.readStoredAPIConfig()
	a.apiMu.Lock()
	running := a.apiServer != nil
	active := a.apiPort
	a.apiMu.Unlock()
	return APIConfig{
		Enabled:     enabled,
		Port:        port,
		Token:       token,
		Admin:       admin,
		Running:     running,
		ActivePort:  active,
		TokenFile:   apiconfig.TokenFilePath(),
		RuntimeFile: apiconfig.RuntimeFilePath(),
		DataDir:     apiconfig.DataDir(),
	}
}

// UpdateAPIConfig persists the API settings (port 0 = auto) and restarts the listener.
func (a *App) UpdateAPIConfig(enabled bool, port int, admin bool) (APIConfig, error) {
	if port < 0 || port > 65535 {
		return APIConfig{}, fmt.Errorf("端口必须在 0-65535 之间（0 表示自动分配）")
	}
	if db.DB == nil {
		return APIConfig{}, fmt.Errorf("数据库尚未初始化")
	}
	_, _, token, _ := a.readStoredAPIConfig()
	if enabled && token == "" {
		generated, err := apiconfig.GenerateToken()
		if err != nil {
			return APIConfig{}, err
		}
		token = generated
	}
	enabledVal := 0
	if enabled {
		enabledVal = 1
	}
	adminVal := 0
	if admin {
		adminVal = 1
	}
	if _, err := db.DB.Exec(
		`INSERT INTO global_config(id,env_file_path,api_enabled,api_port,api_token,api_admin,updated_at) VALUES(1,'',?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET api_enabled=excluded.api_enabled,api_port=excluded.api_port,api_token=excluded.api_token,api_admin=excluded.api_admin,updated_at=excluded.updated_at`,
		enabledVal, port, token, adminVal, time.Now(),
	); err != nil {
		return APIConfig{}, err
	}

	a.apiMu.Lock()
	a.stopAPIServerLocked()
	var startErr error
	if enabled {
		startErr = a.startAPIServerLocked(port, token, admin)
	} else {
		apiconfig.RemoveTokenFile()
	}
	a.apiMu.Unlock()
	if startErr != nil {
		return a.GetAPIConfig(), startErr
	}
	return a.GetAPIConfig(), nil
}

// RegenerateAPIToken issues a new bearer token, invalidating the previous one immediately.
func (a *App) RegenerateAPIToken() (APIConfig, error) {
	if db.DB == nil {
		return APIConfig{}, fmt.Errorf("数据库尚未初始化")
	}
	token, err := apiconfig.GenerateToken()
	if err != nil {
		return APIConfig{}, err
	}
	if _, err := db.DB.Exec(
		`INSERT INTO global_config(id,env_file_path,api_token,updated_at) VALUES(1,'',?,?)
		 ON CONFLICT(id) DO UPDATE SET api_token=excluded.api_token,updated_at=excluded.updated_at`,
		token, time.Now(),
	); err != nil {
		return APIConfig{}, err
	}
	_, _, _, admin := a.readStoredAPIConfig()
	a.apiMu.Lock()
	if a.apiServer != nil {
		a.apiServer.UpdateAuth(token, admin)
		if err := apiconfig.WriteTokenFile(token); err != nil {
			a.apiMu.Unlock()
			return APIConfig{}, fmt.Errorf("更新 token 文件失败: %w", err)
		}
	}
	a.apiMu.Unlock()
	return a.GetAPIConfig(), nil
}

// startAPIServerFromConfig starts the listener at app startup when enabled in settings.
func (a *App) startAPIServerFromConfig() {
	if db.DB == nil {
		return
	}
	enabled, port, token, admin := a.readStoredAPIConfig()
	if !enabled {
		return
	}
	if token == "" {
		generated, err := apiconfig.GenerateToken()
		if err != nil {
			fmt.Println("API token generation error:", err)
			return
		}
		token = generated
		if _, err := db.DB.Exec(`UPDATE global_config SET api_token=?,updated_at=? WHERE id=1`, token, time.Now()); err != nil {
			fmt.Println("API token persist error:", err)
			return
		}
	}
	a.apiMu.Lock()
	defer a.apiMu.Unlock()
	if err := a.startAPIServerLocked(port, token, admin); err != nil {
		fmt.Println("Local API start error:", err)
		return
	}
	fmt.Printf("Local API listening on 127.0.0.1:%d\n", a.apiPort)
}

// startAPIServerLocked requires a.apiMu to be held.
func (a *App) startAPIServerLocked(port int, token string, admin bool) error {
	a.stopAPIServerLocked()
	srv := api.NewServer(a, api.Options{
		Token: token,
		Admin: admin,
		OnChange: func(resource string) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "data:changed", map[string]string{"resource": resource})
			}
		},
	})
	activePort, err := srv.Start(port)
	if err != nil {
		return fmt.Errorf("启动本地 API 失败: %w", err)
	}
	if err := apiconfig.WriteTokenFile(token); err != nil {
		srv.Stop()
		return fmt.Errorf("写入 token 文件失败: %w", err)
	}
	if err := apiconfig.WriteRuntime(apiconfig.RuntimeInfo{
		PID:       os.Getpid(),
		Port:      activePort,
		StartedAt: time.Now().Format(time.RFC3339),
	}); err != nil {
		srv.Stop()
		return fmt.Errorf("写入 runtime 文件失败: %w", err)
	}
	a.apiServer = srv
	a.apiPort = activePort
	return nil
}

// stopAPIServerLocked requires a.apiMu to be held.
func (a *App) stopAPIServerLocked() {
	if a.apiServer != nil {
		a.apiServer.Stop()
		a.apiServer = nil
	}
	a.apiPort = 0
	apiconfig.RemoveRuntime()
}

func (a *App) stopAPIServer() {
	a.apiMu.Lock()
	defer a.apiMu.Unlock()
	a.stopAPIServerLocked()
}

func (a *App) RecordAPIAudit(method, path string, status int) {
	if db.DB == nil {
		return
	}
	db.RecordAPIAudit(method, path, status)
}

func (a *App) GetAPIAudit(limit int) []db.APIAuditEntry {
	if db.DB == nil {
		return []db.APIAuditEntry{}
	}
	return db.ListAPIAudit(limit)
}
