-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

-- Rebuilds the table without project_id, as older SQLite cannot drop columns.

CREATE TABLE whack_history_dg_tmp (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    object_type TEXT NOT NULL,
    object_id INTEGER NOT NULL,
    operation TEXT NOT NULL
);

INSERT INTO whack_history_dg_tmp(id, created_at, object_type, object_id, operation)
SELECT id, created_at, object_type, object_id, operation FROM whack_history;

DROP TABLE whack_history;

ALTER TABLE whack_history_dg_tmp RENAME TO whack_history;

CREATE INDEX IF NOT EXISTS idx_whack_history_created_at ON whack_history(created_at);
