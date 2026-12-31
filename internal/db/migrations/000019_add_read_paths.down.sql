-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

-- The table is rebuilt, which restores the unnamed constraint.
CREATE TABLE project_sandbox_entries_new (
    project_id INTEGER NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('write_dir', 'host', 'env')),
    name TEXT NOT NULL, -- the path, host or variable name
    value TEXT NOT NULL DEFAULT '', -- of a variable only
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, kind, name),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
INSERT INTO project_sandbox_entries_new
SELECT project_id, kind, name, value, created_at FROM project_sandbox_entries
WHERE kind <> 'read_path'
ORDER BY rowid;
DROP TABLE project_sandbox_entries;
ALTER TABLE project_sandbox_entries_new RENAME TO project_sandbox_entries;
