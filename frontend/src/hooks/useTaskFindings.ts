/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect } from 'preact/hooks';
import { RETRY_MS } from './retry';
import type { Finding } from '../types';

/**
 * The findings of a task, fetched while shown and again when revision changes.
 * What was fetched before is kept until then, and if the fetch fails, which is
 * retried.
 */
export function useTaskFindings(taskId: number, revision: number, shown: boolean) {
  const [findings, setFindings] = useState<Finding[]>();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!shown) return;
    let superseded = false;
    let retry: ReturnType<typeof setTimeout>;
    // Not on a retry: the failure stays shown until one succeeds.
    setFailed(false);
    const load = () => {
      fetch(`/api/tasks/${taskId}/findings`)
        .then(async (res) => {
          if (!res.ok) throw new Error(`Failed to fetch findings: ${res.status}`);
          const data = (await res.json()) as Finding[];
          if (superseded) return;
          setFindings(data);
          setFailed(false);
        })
        .catch((err) => {
          if (superseded) return;
          console.error('Error fetching findings:', err);
          setFailed(true);
          retry = setTimeout(load, RETRY_MS);
        });
    };
    load();
    return () => {
      superseded = true;
      clearTimeout(retry);
    };
  }, [taskId, revision, shown]);

  return { findings, failed };
}
