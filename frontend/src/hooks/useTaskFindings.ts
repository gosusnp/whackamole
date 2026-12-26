/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect } from 'preact/hooks';
import type { Finding } from '../types';

/**
 * The findings of a task, fetched while shown and again when revision changes.
 * What was fetched before is kept until then, and if the fetch fails.
 */
export function useTaskFindings(taskId: number, revision: number, shown: boolean) {
  const [findings, setFindings] = useState<Finding[]>();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!shown) return;
    let superseded = false;
    setFailed(false);
    fetch(`/api/tasks/${taskId}/findings`)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch findings: ${res.status}`);
        const data = (await res.json()) as Finding[];
        if (!superseded) setFindings(data);
      })
      .catch((err) => {
        if (superseded) return;
        console.error('Error fetching findings:', err);
        setFailed(true);
      });
    return () => {
      superseded = true;
    };
  }, [taskId, revision, shown]);

  return { findings, failed };
}
