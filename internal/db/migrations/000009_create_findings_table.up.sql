-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

CREATE TABLE IF NOT EXISTS findings (
    task_id INTEGER NOT NULL,
    kind TEXT NOT NULL,
    seq INTEGER NOT NULL,
    owner TEXT NOT NULL,
    assignee TEXT NOT NULL,
    from_user BOOLEAN NOT NULL DEFAULT 0,
    location TEXT NOT NULL DEFAULT '',
    what TEXT NOT NULL,
    state TEXT NOT NULL,
    resolution TEXT NOT NULL DEFAULT '',
    owner_note TEXT NOT NULL DEFAULT '',
    assignee_note TEXT NOT NULL DEFAULT '',
    user_question TEXT NOT NULL DEFAULT '',
    user_answer TEXT NOT NULL DEFAULT '',
    answered_by TEXT NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (task_id, kind, seq),
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);

CREATE TRIGGER IF NOT EXISTS update_findings_updated_at
AFTER UPDATE ON findings
BEGIN
    UPDATE findings SET updated_at = CURRENT_TIMESTAMP WHERE rowid = OLD.rowid;
END;
