-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

ALTER TABLE projects ADD COLUMN checker_sandbox INTEGER NOT NULL DEFAULT 1;
ALTER TABLE projects ADD COLUMN checker_repo_settings INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS project_sandbox_entries (
    project_id INTEGER NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('write_dir', 'host', 'env')),
    name TEXT NOT NULL, -- the directory, host or variable name
    value TEXT NOT NULL DEFAULT '', -- of a variable only
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, kind, name),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
