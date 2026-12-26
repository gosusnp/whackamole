-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

CREATE TABLE IF NOT EXISTS project_commands (
    project_id INTEGER NOT NULL,
    command TEXT NOT NULL,
    description TEXT NOT NULL,
    roles TEXT NOT NULL DEFAULT '', -- comma separated; empty means every role
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, command),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
