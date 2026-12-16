package db

import (
	"database/sql"
	"time"
)

const apiAuditRetention = 500

// RecordAPIAudit stores a mutating API request and trims the audit log to the newest entries.
func RecordAPIAudit(method, path string, status int) {
	if _, err := ExecWrite(`INSERT INTO api_audit(method,path,status,created_at) VALUES(?,?,?,?)`,
		method, path, status, time.Now()); err != nil {
		return
	}
	_, _ = ExecWrite(`DELETE FROM api_audit WHERE id NOT IN (SELECT id FROM api_audit ORDER BY id DESC LIMIT ?)`, apiAuditRetention)
}

func ListAPIAudit(limit int) []APIAuditEntry {
	if limit <= 0 {
		limit = 50
	}
	if limit > apiAuditRetention {
		limit = apiAuditRetention
	}
	rows, err := DB.Query(`SELECT id,method,path,status,created_at FROM api_audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return []APIAuditEntry{}
	}
	defer rows.Close()

	entries := []APIAuditEntry{}
	for rows.Next() {
		var e APIAuditEntry
		var createdAt sql.NullTime
		if err := rows.Scan(&e.ID, &e.Method, &e.Path, &e.Status, &createdAt); err != nil {
			continue
		}
		if createdAt.Valid {
			e.CreatedAt = createdAt.Time
		}
		entries = append(entries, e)
	}
	return entries
}
