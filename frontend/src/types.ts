/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

export type TaskType = 'feat' | 'bug' | 'docs' | 'refactor' | 'chore';
export type TaskStatus =
  | 'notStarted'
  | 'inProgress'
  | 'review'
  | 'blocked'
  | 'completed'
  | 'closed';

export interface Task {
  id: number;
  projectId: number;
  name: string;
  description: string;
  type: TaskType;
  status: TaskStatus;
}

export type GlobalConfigKey = 'mcp_instructions' | 'local_md_template';

export interface GlobalConfig {
  key: GlobalConfigKey;
  value: string;
}

export const ROLES = ['coder', 'reviewer', 'ux', 'security', 'architect', 'prompt'] as const;
export type Role = (typeof ROLES)[number];

export interface ProjectCommand {
  command: string;
  description: string;
  /** Empty means every role. */
  roles: Role[];
}

export interface History {
  id: number;
  createdAt: string;
  objectType: string;
  objectId: number;
  projectId: number;
  operation: string;
}
