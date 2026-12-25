-- Copyright 2026 Jimmy Ma
-- SPDX-License-Identifier: MIT

ALTER TABLE findings ADD COLUMN answered_by TEXT NOT NULL DEFAULT '';

-- Only the owner records an answer.
UPDATE findings SET answered_by = owner WHERE user_answer != '';
