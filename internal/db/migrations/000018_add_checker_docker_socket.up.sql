-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

ALTER TABLE projects ADD COLUMN checker_docker_socket INTEGER NOT NULL DEFAULT 0;
