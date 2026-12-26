-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

CREATE TABLE IF NOT EXISTS task_steps (
    task_id INTEGER NOT NULL,
    seq INTEGER NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL,
    UNIQUE (task_id, seq),
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);

-- A topic means the role was consulted.
CREATE TABLE IF NOT EXISTS task_agents (
    task_id INTEGER NOT NULL,
    role TEXT NOT NULL,
    topic TEXT NOT NULL DEFAULT '',
    review TEXT NOT NULL DEFAULT '',
    UNIQUE (task_id, role),
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);
