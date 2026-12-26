/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/preact';
import { TaskList } from './TaskList';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Session, Task, TaskEvent } from '../types';

vi.mock('./CreateTaskDialog', () => ({ CreateTaskDialog: () => <div /> }));
vi.mock('./CrewSettingsDialog', () => ({ CrewSettingsDialog: () => <div /> }));

const task: Task = {
  id: 7,
  projectId: 1,
  name: 'Crewed task',
  description: 'The description',
  type: 'feat',
  status: 'inProgress',
};

const entry: Session = {
  taskId: 7,
  role: 'coder',
  sessionId: 'coder-id',
  sessionName: 'whack-7-coder',
  createdAt: '2026-01-02T03:04:05Z',
};

const changed: TaskEvent[] = [{ projectId: 1, taskId: 7, operation: 'update' }];

describe('TaskList sessions', () => {
  let sessions: Session[];
  let fail: boolean;

  beforeEach(() => {
    sessions = [entry];
    fail = false;
    vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const isSessions = url.startsWith('/api/sessions');
        const data = isSessions ? sessions : url.startsWith('/api/findings') ? [] : [task];
        const ok = !(fail && isSessions);
        return { ok, status: ok ? 200 : 500, json: async () => data };
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const list = (sessionEvents?: TaskEvent[]) => (
    <DeletionProvider>
      <TaskList projectId={1} sessionEvents={sessionEvents} />
    </DeletionProvider>
  );

  const openSessions = async () => {
    const tab = await screen.findByRole('tab', { name: 'Sessions (1)' });
    fireEvent.mouseDown(tab, { button: 0 });
  };

  it("shows a task's sessions, and fetches them again when they change", async () => {
    // Another task's entry is not counted on this one.
    sessions = [entry, { ...entry, taskId: 8 }];
    const { rerender } = render(list());
    await openSessions();

    sessions = [entry, { ...entry, role: 'reviewer', sessionId: 'reviewer-id' }];
    rerender(list(changed));

    await screen.findByText('reviewer-id');
    expect(screen.getByRole('tab', { name: 'Sessions (2)' })).toBeTruthy();
  });

  it('says so when the sessions cannot be loaded at all', async () => {
    fail = true;
    render(list());

    await screen.findByText("Couldn't load sessions.");
    expect(screen.queryByRole('tab')).toBeNull();
  });

  it('keeps the sessions shown when they cannot be refreshed', async () => {
    const { rerender } = render(list());
    await openSessions();

    fail = true;
    rerender(list(changed));

    await screen.findByText("Couldn't refresh sessions.");
    expect(screen.getByText('coder-id')).toBeTruthy();
    expect(screen.queryByText("Couldn't load sessions.")).toBeNull();
  });
});
