// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"

	"github.com/gosusnp/whackamole/internal/types"
)

type HistoryStore struct {
	db *sql.DB
}

func NewHistoryStore(db *sql.DB) *HistoryStore {
	return &HistoryStore{db: db}
}

// AddUpdateTx inserts a new event record using an existing transaction.
// It does NOT perform cleanup to avoid side effects in the transaction.
func (s *HistoryStore) AddUpdateTx(tx *sql.Tx, objectType string, objectID int64, projectID int64, operation string) error {
	if objectType == "" || operation == "" {
		return fmt.Errorf("object type and operation cannot be empty")
	}

	query := "INSERT INTO whack_history (object_type, object_id, project_id, operation) VALUES (?, ?, ?, ?)"
	_, err := tx.Exec(query, objectType, objectID, projectID, operation)
	if err != nil {
		return fmt.Errorf("failed to add history update in tx: %w", err)
	}
	return nil
}

// GetUpdates returns the records that follow after, oldest first, or those of the
// last hour if after is 0. Then it purges old ones.
//
// The position is a record's ID, not its time: several records can share the
// second they were written in.
func (s *HistoryStore) GetUpdates(after types.HistoryID) ([]types.History, error) {
	defer s.cleanup()

	where, args := "id > ?", []any{after}
	if after == 0 {
		where, args = "created_at > datetime('now', '-1 hour')", nil
	}
	query := "SELECT id, created_at, object_type, object_id, project_id, operation FROM whack_history WHERE " + where + " ORDER BY id"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get history updates: %w", err)
	}
	defer rows.Close()

	var updates []types.History
	for rows.Next() {
		var h types.History
		if err := rows.Scan(&h.ID, &h.CreatedAt, &h.ObjectType, &h.ObjectID, &h.ProjectID, &h.Operation); err != nil {
			return nil, fmt.Errorf("failed to scan history update: %w", err)
		}
		updates = append(updates, h)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return updates, nil
}

func (s *HistoryStore) cleanup() {
	_, _ = s.db.Exec("DELETE FROM whack_history WHERE created_at < datetime('now', '-7 days');")
}
