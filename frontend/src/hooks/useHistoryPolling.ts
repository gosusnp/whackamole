/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useEffect, useCallback, useRef } from 'preact/hooks';
import type { History, TaskEvent } from '../types';

export function useHistoryPolling(
  selectedProjectId: string | undefined,
  onTaskEvents: (events: TaskEvent[]) => void,
  onProjectEvent: () => void,
  onNotification: (projectId: number, taskId: number, operation: string) => void,
  onFindingEvents?: (events: TaskEvent[]) => void,
  onSessionEvents?: (events: TaskEvent[]) => void,
) {
  // Unset until a change is seen: the server then answers with the last hour.
  const lastHistoryIdRef = useRef<number>();
  const isPollingRef = useRef(false);

  const pollHistory = useCallback(
    async (isMounted: () => boolean) => {
      if (isPollingRef.current) return;

      isPollingRef.current = true;

      try {
        const after = lastHistoryIdRef.current;
        const res = await fetch(after ? `/api/history?afterHistoryId=${after}` : '/api/history');
        if (!res.ok) throw new Error('Failed to fetch history');
        const updates = (await res.json()) as History[];

        if (!isMounted()) return;

        if (updates && updates.length > 0) {
          lastHistoryIdRef.current = updates[updates.length - 1].id;
          const taskEvents: TaskEvent[] = [];

          const findingEvents: TaskEvent[] = [];
          const sessionEvents: TaskEvent[] = [];

          for (const update of updates) {
            if (update.objectType === 'task') {
              const pid = update.projectId;

              if (String(pid) === selectedProjectId) {
                taskEvents.push({
                  projectId: pid,
                  taskId: update.objectId,
                  operation: update.operation,
                });
              } else {
                onNotification(pid, update.objectId, update.operation);
              }
            } else if (update.objectType === 'plan') {
              // Fetches the task again. Only on screen: it raises no notification.
              if (String(update.projectId) === selectedProjectId) {
                taskEvents.push({
                  projectId: update.projectId,
                  taskId: update.objectId,
                  operation: 'update',
                });
              }
            } else if (update.objectType === 'finding') {
              // Only of the project on screen: they raise no notification.
              if (String(update.projectId) === selectedProjectId) {
                findingEvents.push({
                  projectId: update.projectId,
                  taskId: update.objectId,
                  operation: update.operation,
                });
              }
            } else if (update.objectType === 'session') {
              // Only of the project on screen: they raise no notification.
              if (String(update.projectId) === selectedProjectId) {
                sessionEvents.push({
                  projectId: update.projectId,
                  taskId: update.objectId,
                  operation: update.operation,
                });
              }
            } else if (update.objectType === 'project') {
              onProjectEvent();
            }
          }
          if (taskEvents.length > 0) onTaskEvents(taskEvents);
          if (findingEvents.length > 0) onFindingEvents?.(findingEvents);
          if (sessionEvents.length > 0) onSessionEvents?.(sessionEvents);
        }
      } catch (err) {
        console.error('Error polling history:', err);
      } finally {
        isPollingRef.current = false;
      }
    },
    [
      selectedProjectId,
      onTaskEvents,
      onProjectEvent,
      onNotification,
      onFindingEvents,
      onSessionEvents,
    ],
  );

  useEffect(() => {
    let isMounted = true;
    const checkMounted = () => isMounted;

    const interval = setInterval(() => pollHistory(checkMounted), 5000);
    pollHistory(checkMounted);

    return () => {
      isMounted = false;
      clearInterval(interval);
    };
  }, [pollHistory]);
}
