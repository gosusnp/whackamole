/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useCallback, useRef } from 'preact/hooks';
import { RETRY_MS } from './retry';
import type { FindingSummary, TaskEvent } from '../types';

/**
 * The finding counts of a project's tasks. A task's revision changes when its
 * findings do, even if its counts stay the same.
 */
export function useFindingSummaries(projectId: number, findingEvents?: TaskEvent[]) {
  const [summaries, setSummaries] = useState<Map<number, FindingSummary>>();
  const [failed, setFailed] = useState(false);
  const [revisions, setRevisions] = useState<Record<number, number>>({});
  // Only the latest request counts: an older one may answer after it.
  const latest = useRef(0);
  const retry = useRef<ReturnType<typeof setTimeout>>();

  const refresh = useCallback(() => {
    clearTimeout(retry.current);
    const request = ++latest.current;
    fetch(`/api/findings?projectId=${projectId}`)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch finding counts: ${res.status}`);
        const data = (await res.json()) as FindingSummary[];
        if (request !== latest.current) return;
        setSummaries(new Map(data.map((s) => [s.taskId, s])));
        setFailed(false);
      })
      .catch((err) => {
        if (request !== latest.current) return;
        console.error('Error fetching finding counts:', err);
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
    const changed = (findingEvents ?? []).filter((e) => e.projectId === projectId);
    if (changed.length === 0) return;
    setRevisions((prev) => {
      const next = { ...prev };
      for (const { taskId } of changed) next[taskId] = (next[taskId] ?? 0) + 1;
      return next;
    });
    refresh();
  }, [findingEvents]);

  return {
    summaries,
    revisions,
    /** No counts at all, so that tasks with findings cannot be told apart. */
    unavailable: failed && !summaries,
  };
}
