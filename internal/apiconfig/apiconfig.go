// Package apiconfig holds the on-disk contract shared between the PyLot
// desktop app (which runs the local HTTP API) and the pylot-cli binary
// (which discovers the port and token written here).
package apiconfig

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// DefaultPort is the loopback port the API tries first; 0 in settings means auto.
const DefaultPort = 17321

// RuntimeInfo is written to runtime.json while the API server is listening.
type RuntimeInfo struct {
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
	StartedAt string `json:"startedAt"`
}

// DataDir returns the per-user directory holding runtime.json and api_token.
func DataDir() string {
	if dir := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); dir != "" {
		return filepath.Join(dir, "PyLot")
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "PyLot")
	}
	return filepath.Join(os.TempDir(), "PyLot")
}

func TokenFilePath() string   { return filepath.Join(DataDir(), "api_token") }
func RuntimeFilePath() string { return filepath.Join(DataDir(), "runtime.json") }

// GenerateToken returns a 32-byte random token encoded as hex.
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func WriteTokenFile(token string) error {
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(TokenFilePath(), []byte(token+"\n"), 0o600)
}

func ReadTokenFile() string {
	b, err := os.ReadFile(TokenFilePath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func RemoveTokenFile() { _ = os.Remove(TokenFilePath()) }

func WriteRuntime(info RuntimeInfo) error {
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return os.WriteFile(RuntimeFilePath(), b, 0o600)
}

func ReadRuntime() (RuntimeInfo, error) {
	var info RuntimeInfo
	b, err := os.ReadFile(RuntimeFilePath())
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(b, &info); err != nil {
		return info, err
	}
	return info, nil
}

func RemoveRuntime() { _ = os.Remove(RuntimeFilePath()) }
