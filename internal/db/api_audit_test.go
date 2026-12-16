package db

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func withTempDB(t *testing.T) func() {
	t.Helper()
	original := DB
	database, err := sql.Open("sqlite", "file:apiconfig_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	DB = database
	if err := createTables(); err != nil {
		database.Close()
		DB = original
		t.Fatal(err)
	}
	return func() {
		database.Close()
		DB = original
	}
}

func TestGlobalConfigHasAPIColumns(t *testing.T) {
	cleanup := withTempDB(t)
	defer cleanup()

	if _, err := DB.Exec(`INSERT INTO global_config(id,env_file_path,updated_at) VALUES(1,'',CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	var enabled, port, admin int
	var token string
	if err := DB.QueryRow(`SELECT api_enabled,api_port,api_token,api_admin FROM global_config WHERE id=1`).
		Scan(&enabled, &port, &token, &admin); err != nil {
		t.Fatalf("api columns missing: %v", err)
	}
	if enabled != 0 || port != 17321 || token != "" || admin != 0 {
		t.Fatalf("unexpected defaults: enabled=%d port=%d token=%q admin=%d", enabled, port, token, admin)
	}
}

func TestRecordAPIAuditTrimsAndListsNewestFirst(t *testing.T) {
	cleanup := withTempDB(t)
	defer cleanup()

	for i := 0; i < apiAuditRetention+5; i++ {
		RecordAPIAudit("POST", "/api/v1/scripts", 200)
	}
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM api_audit`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != apiAuditRetention {
		t.Fatalf("audit count = %d, want %d", count, apiAuditRetention)
	}
	entries := ListAPIAudit(0)
	if len(entries) == 0 || entries[0].ID <= entries[len(entries)-1].ID {
		t.Fatalf("expected newest-first audit entries, got %d entries", len(entries))
	}
	if entries[0].Method != "POST" || entries[0].Path != "/api/v1/scripts" || entries[0].Status != 200 {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}
