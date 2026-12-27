/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useCallback, useRef } from 'preact/hooks';
import { RETRY_MS } from './retry';
import type { Session, TaskEvent } from '../types';

/** The sessions of a project's tasks, fetched again when one of them changes. */
export function useTaskSessions(projectId: number, sessionEvents?: TaskEvent[]) {
  const [byTask, setByTask] = useState<Map<number, Session[]>>();
  const [failed, setFailed] = useState(false);
  // Only the latest request counts: an older one may answer after it.
  const latest = useRef(0);
  const retry = useRef<ReturnType<typeof setTimeout>>();

  const refresh = useCallback(() => {
    clearTimeout(retry.current);
    const request = ++latest.current;
    fetch(`/api/sessions?projectId=${projectId}`)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch sessions: ${res.status}`);
        const data = (await res.json()) as Session[];
        if (request !== latest.current) return;
        const next = new Map<number, Session[]>();
        for (const entry of data) {
          const entries = next.get(entry.taskId);
          if (entries) entries.push(entry);
          else next.set(entry.taskId, [entry]);
        }
        setByTask(next);
        setFailed(false);
      })
      .catch((err) => {
        if (request !== latest.current) return;
        console.error('Error fetching sessions:', err);
        setFailed(true);
        retry.current = setTimeout(refresh, RETRY_MS);
      });
  }, [projectId]);

  useEffect(() => {
    refresh();
    return () => {
      // A request still in flight must not schedule another retry.
      latest.current++;
      clearTimeout(retry.current);
    };
  }, [refresh]);

  useEffect(() => {
    if (sessionEvents?.some((e) => e.projectId === projectId)) refresh();
  }, [sessionEvents]);

  return {
    byTask,
    failed,
    /** Nothing at all, so that no task can show its sessions. */
    unavailable: failed && !byTask,
  };
}
