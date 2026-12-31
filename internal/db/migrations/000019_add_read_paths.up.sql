-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

-- SQLite can only change a CHECK constraint that has a name: the table is
-- rebuilt, and the constraint named for next time.
CREATE TABLE project_sandbox_entries_new (
    project_id INTEGER NOT NULL,
    kind TEXT NOT NULL CONSTRAINT sandbox_kinds CHECK (kind IN ('read_path', 'write_dir', 'host', 'env')),
    name TEXT NOT NULL, -- the path, host or variable name
    value TEXT NOT NULL DEFAULT '', -- of a variable only
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, kind, name),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
INSERT INTO project_sandbox_entries_new
SELECT project_id, kind, name, value, created_at FROM project_sandbox_entries
ORDER BY rowid;
DROP TABLE project_sandbox_entries;
ALTER TABLE project_sandbox_entries_new RENAME TO project_sandbox_entries;
