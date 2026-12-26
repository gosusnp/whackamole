/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { Task } from './types';

export function updateTask(
  taskId: number,
  updates: Partial<Pick<Task, 'name' | 'description' | 'type' | 'status'>>,
) {
  return fetch(`/api/tasks/${taskId}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(updates),
  });
}

/** keepalive lets the request finish when the page is being left. */
export function deleteTask(taskId: number) {
  return fetch(`/api/tasks/${taskId}`, { method: 'DELETE', keepalive: true });
}
