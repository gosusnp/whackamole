/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useCallback } from 'preact/hooks';
import { NO_FILTER } from '../components/TaskFilters';
import type { TaskFilter } from '../components/TaskFilters';
import { TASK_STATUSES, TASK_TYPES } from '../types';

const storageKey = (projectId: number) => `whack-task-filter-${projectId}`;

// An unknown value would hide every task, with no chip to remove it.
const known = (stored: unknown, values: readonly string[]) =>
  Array.isArray(stored) ? values.filter((value) => stored.includes(value)) : [];

function load(projectId: number): TaskFilter {
  try {
    const stored = JSON.parse(sessionStorage.getItem(storageKey(projectId)) ?? '{}');
    return {
      query: typeof stored.query === 'string' ? stored.query : '',
      statuses: known(stored.statuses, TASK_STATUSES),
      types: known(stored.types, TASK_TYPES),
    };
  } catch {
    return NO_FILTER;
  }
}

/** A project's task filter, kept for as long as the browser tab is open. */
export function useTaskFilter(projectId: number) {
  const [filter, setFilter] = useState(() => load(projectId));

  const saveFilter = useCallback(
    (next: TaskFilter) => {
      setFilter(next);
      try {
        sessionStorage.setItem(storageKey(projectId), JSON.stringify(next));
      } catch {
        // Storage is full or blocked: the filter still works until the page goes.
      }
    },
    [projectId],
  );

  return [filter, saveFilter] as const;
}
