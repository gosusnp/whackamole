-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

DROP TABLE IF EXISTS project_sandbox_entries;
ALTER TABLE projects DROP COLUMN checker_repo_settings;
ALTER TABLE projects DROP COLUMN checker_sandbox;
