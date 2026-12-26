/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { createContext } from 'preact';
import type { ComponentChildren } from 'preact';
import { useContext, useState, useCallback, useRef, useEffect } from 'preact/hooks';
import { deleteTask } from '../api';

export const DELETION_DURATION = 10000;

interface DeletionInfo {
  taskId: number;
  startTime: number;
  /** The request is on its way: it can no longer be undone. */
  sent: boolean;
}

interface DeletionContextType {
  startDeletion: (taskId: number, projectId: number) => void;
  cancelDeletion: (taskId: number) => void;
  /** Deletes a project's pending tasks now. */
  commitProject: (projectId: number) => void;
  getDeletion: (taskId: number) => DeletionInfo | undefined;
  /** Set if the last deletion failed: the server's reason, empty if it gave none. */
  getFailure: (taskId: number) => string | undefined;
  deletedIds: ReadonlySet<number>;
  /** Whether this page asked for the task's deletion, answered or not. */
  isSentHere: (taskId: number) => boolean;
  subscribe: (callback: (now: number) => void) => () => void;
}

const DeletionContext = createContext<DeletionContextType | undefined>(undefined);

/** A deletion not sent yet. */
interface Scheduled {
  projectId: number;
  timer: ReturnType<typeof setTimeout>;
}

function without<K, V>(map: ReadonlyMap<K, V>, key: K) {
  const next = new Map(map);
  next.delete(key);
  return next;
}

// The timers live here, not in the task cards, so that they run whatever is on screen.
export function DeletionProvider({ children }: { children: ComponentChildren }) {
  const [pendingDeletions, setPendingDeletions] = useState<Record<number, DeletionInfo>>({});
  const [deletedIds, setDeletedIds] = useState<ReadonlySet<number>>(new Set<number>());
  const [failures, setFailures] = useState<ReadonlyMap<number, string>>(new Map<number, string>());
  const scheduled = useRef(new Map<number, Scheduled>());
  // A ref: the history can report a deletion before its request is answered.
  const sentIds = useRef(new Set<number>());
  const listeners = useRef<Set<(now: number) => void>>(new Set());
  const rafRef = useRef<number>();

  const tick = useCallback(() => {
    if (listeners.current.size === 0) {
      rafRef.current = undefined;
      return;
    }

    const now = Date.now();
    // Safe iteration even if listeners are removed during callback
    Array.from(listeners.current).forEach((cb) => cb(now));

    if (listeners.current.size > 0) {
      rafRef.current = requestAnimationFrame(tick);
    } else {
      rafRef.current = undefined;
    }
  }, []);

  const subscribe = useCallback(
    (cb: (now: number) => void) => {
      listeners.current.add(cb);
      if (listeners.current.size === 1 && !rafRef.current) {
        rafRef.current = requestAnimationFrame(tick);
      }
      return () => {
        listeners.current.delete(cb);
        if (listeners.current.size === 0 && rafRef.current) {
          cancelAnimationFrame(rafRef.current);
          rafRef.current = undefined;
        }
      };
    },
    [tick],
  );

  const forget = useCallback((taskId: number) => {
    setPendingDeletions((prev) => {
      const next = { ...prev };
      delete next[taskId];
      return next;
    });
  }, []);

  const commit = useCallback(
    async (taskId: number) => {
      const entry = scheduled.current.get(taskId);
      if (!entry) return;
      clearTimeout(entry.timer);
      scheduled.current.delete(taskId);
      sentIds.current.add(taskId);
      setPendingDeletions((prev) => ({ ...prev, [taskId]: { ...prev[taskId], sent: true } }));

      let failure: string | undefined;
      try {
        const response = await deleteTask(taskId);
        if (!response.ok) failure = (await response.text()).trim();
      } catch (err) {
        console.error('Error deleting task:', err);
        failure = '';
      }
      if (failure === undefined) {
        setDeletedIds((prev) => new Set(prev).add(taskId));
      } else {
        sentIds.current.delete(taskId);
        setFailures((prev) => new Map(prev).set(taskId, failure));
      }
      forget(taskId);
    },
    [forget],
  );

  const startDeletion = useCallback(
    (taskId: number, projectId: number) => {
      if (scheduled.current.has(taskId)) return;
      const timer = setTimeout(() => commit(taskId), DELETION_DURATION);
      scheduled.current.set(taskId, { projectId, timer });
      setFailures((prev) => without(prev, taskId));
      setPendingDeletions((prev) => ({
        ...prev,
        [taskId]: { taskId, startTime: Date.now(), sent: false },
      }));
    },
    [commit],
  );

  const cancelDeletion = useCallback(
    (taskId: number) => {
      const entry = scheduled.current.get(taskId);
      if (!entry) return;
      clearTimeout(entry.timer);
      scheduled.current.delete(taskId);
      forget(taskId);
    },
    [forget],
  );

  const commitProject = useCallback(
    (projectId: number) => {
      for (const [taskId, entry] of scheduled.current) {
        if (entry.projectId === projectId) commit(taskId);
      }
    },
    [commit],
  );

  // Leaving the page, by reload or close, confirms what is pending.
  useEffect(() => {
    const commitAll = () => {
      for (const taskId of scheduled.current.keys()) commit(taskId);
    };
    window.addEventListener('pagehide', commitAll);
    return () => {
      window.removeEventListener('pagehide', commitAll);
      scheduled.current.forEach((entry) => clearTimeout(entry.timer));
    };
  }, [commit]);

  const isSentHere = useCallback((taskId: number) => sentIds.current.has(taskId), []);
  const getDeletion = useCallback((taskId: number) => pendingDeletions[taskId], [pendingDeletions]);
  const getFailure = useCallback((taskId: number) => failures.get(taskId), [failures]);

  return (
    <DeletionContext.Provider
      value={{
        startDeletion,
        cancelDeletion,
        commitProject,
        getDeletion,
        getFailure,
        deletedIds,
        isSentHere,
        subscribe,
      }}
    >
      {children}
    </DeletionContext.Provider>
  );
}

export function useDeletion() {
  const context = useContext(DeletionContext);
  if (context === undefined) {
    throw new Error('useDeletion must be used within a DeletionProvider');
  }
  return context;
}
