/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useEffect, useCallback, useRef } from 'preact/hooks';
import { ALL_TAB } from '../types';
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
  // The first answer is what happened before the page loaded: no news to badge.
  const hasPolledRef = useRef(false);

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

        const isFirstPoll = !hasPolledRef.current;
        hasPolledRef.current = true;

        if (updates && updates.length > 0) {
          lastHistoryIdRef.current = updates[updates.length - 1].id;
          const taskEvents: TaskEvent[] = [];

          const findingEvents: TaskEvent[] = [];
          const sessionEvents: TaskEvent[] = [];

          const onScreen = (projectId: number) =>
            selectedProjectId === ALL_TAB || String(projectId) === selectedProjectId;

          for (const update of updates) {
            if (update.objectType === 'task') {
              const pid = update.projectId;

              if (onScreen(pid)) {
                taskEvents.push({
                  projectId: pid,
                  taskId: update.objectId,
                  operation: update.operation,
                });
              }
              // All projects shows the change, but the project's own tab is still unvisited.
              if (!isFirstPoll && String(pid) !== selectedProjectId) {
                onNotification(pid, update.objectId, update.operation);
              }
            } else if (update.objectType === 'plan') {
              // Fetches the task again. Only on screen: it raises no notification.
              if (onScreen(update.projectId)) {
                taskEvents.push({
                  projectId: update.projectId,
                  taskId: update.objectId,
                  operation: 'update',
                });
              }
            } else if (update.objectType === 'finding') {
              // Only of projects on screen: they raise no notification.
              if (onScreen(update.projectId)) {
                findingEvents.push({
                  projectId: update.projectId,
                  taskId: update.objectId,
                  operation: update.operation,
                });
              }
            } else if (update.objectType === 'session') {
              // Only of projects on screen: they raise no notification.
              if (onScreen(update.projectId)) {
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
