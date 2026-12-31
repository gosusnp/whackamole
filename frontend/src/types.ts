/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

export const TASK_TYPES = ['feat', 'bug', 'docs', 'refactor', 'chore'] as const;
export type TaskType = (typeof TASK_TYPES)[number];
export const TASK_STATUSES = [
  'notStarted',
  'inProgress',
  'review',
  'blocked',
  'completed',
  'closed',
] as const;
export type TaskStatus = (typeof TASK_STATUSES)[number];
export const STATUS_LABELS: Record<TaskStatus, string> = {
  notStarted: 'NOT STARTED',
  inProgress: 'IN PROGRESS',
  review: 'REVIEW',
  blocked: 'BLOCKED',
  completed: 'COMPLETED',
  closed: 'CLOSED',
};

export interface Task {
  id: number;
  projectId: number;
  name: string;
  description: string;
  type: TaskType;
  status: TaskStatus;
  steps?: Step[];
  agents?: TaskAgent[];
}

export interface Step {
  number: number;
  title: string;
  status: 'todo' | 'doing' | 'done';
}

/** What a task's plan records about a checking role. */
export interface TaskAgent {
  role: Role;
  /** Of the last consultation. */
  topic?: string;
  review?: 'expected' | 'asked' | 'done';
}

export type GlobalConfigKey = 'mcp_instructions';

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

export interface TaskEvent {
  projectId: number;
  taskId: number;
  operation: string;
}

export interface Sandbox {
  enabled: boolean;
  repoSettings: boolean;
  dockerSocket: boolean;
  readPaths: string[];
  writeDirs: string[];
  hosts: string[];
  env: { name: string; value: string }[];
  /** Entries that weaken the sandbox. */
  warnings: string[];
  /** Stored entries that are not used. */
  invalid: { kind: 'read' | 'write' | 'host' | 'env'; name: string; reason: string }[];
  /** Why checkers cannot be sandboxed on this machine. */
  unavailable?: string;
  /** Why checkers cannot get the Docker socket. */
  dockerSocketUnavailable?: string;
  /** Set where that can never change. */
  dockerSocketUnsupported?: boolean;
}

export interface History {
  id: number;
  createdAt: string;
  objectType: string;
  objectId: number;
  projectId: number;
  operation: string;
}

export interface Finding {
  id: string;
  kind: 'blocker' | 'suggestion' | 'nit' | 'question';
  owner: Role;
  assignee: Role;
  fromUser: boolean;
  where: string;
  what: string;
  state: 'open' | 'fixed' | 'declined' | 'closed';
  resolution?: 'fixed' | 'declined' | 'withdrawn';
  ownerNote?: string;
  assigneeNote?: string;
  userQuestion?: string;
  userAnswer?: string;
}

/** The session holding a role on a task. */
export interface Session {
  taskId: number;
  role: Role | 'doctor';
  sessionId: string;
  sessionName: string;
  cwd?: string;
  /** When the role was registered. */
  createdAt: string;
}

/** The findings of one task, counted. */
export interface FindingSummary {
  taskId: number;
  notClosed: number;
  needsUser: number;
}

/** The tab that lists every project's tasks. Project tabs are named by their ID. */
export const ALL_TAB = 'all';
