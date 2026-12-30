/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useCallback } from 'preact/hooks';
import { NO_FILTER } from '../components/TaskFilters';
import type { TaskFilter } from '../components/TaskFilters';
import { ALL_TAB, TASK_STATUSES, TASK_TYPES } from '../types';

/** A project, or the All projects tab, which has a filter of its own. */
type Scope = number | typeof ALL_TAB;

const storageKey = (scope: Scope) => `whack-task-filter-${scope}`;

// An unknown value would hide every task, with no chip to remove it.
const known = (stored: unknown, values: readonly string[]) =>
  Array.isArray(stored) ? values.filter((value) => stored.includes(value)) : [];

function load(scope: Scope): TaskFilter {
  try {
    const stored = JSON.parse(sessionStorage.getItem(storageKey(scope)) ?? '{}');
    return {
      query: typeof stored.query === 'string' ? stored.query : '',
      statuses: known(stored.statuses, TASK_STATUSES),
      types: known(stored.types, TASK_TYPES),
    };
  } catch {
    return NO_FILTER;
  }
}

/** A task filter, kept for as long as the browser tab is open. */
export function useTaskFilter(scope: Scope) {
  const [filter, setFilter] = useState(() => load(scope));

  const saveFilter = useCallback(
    (next: TaskFilter) => {
      setFilter(next);
      try {
        sessionStorage.setItem(storageKey(scope), JSON.stringify(next));
      } catch {
        // Storage is full or blocked: the filter still works until the page goes.
      }
    },
    [scope],
  );

  return [filter, saveFilter] as const;
}
