/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { render, screen, fireEvent, waitFor } from '@testing-library/preact';
import { describe, it, expect, vi, afterEach } from 'vitest';
import { TaskItem } from './TaskItem';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Task, Session } from '../types';

const task: Task = {
  id: 1,
  projectId: 1,
  name: 'Task',
  description: 'The ask',
  type: 'feat',
  status: 'inProgress',
};

const coder: Session = {
  taskId: 1,
  role: 'coder',
  sessionId: 'coder-id',
  sessionName: 'whack-1-coder',
  cwd: '/repo',
  createdAt: '2026-01-02T03:04:05Z',
};

const reviewer: Session = {
  taskId: 1,
  role: 'reviewer',
  sessionId: 'reviewer-id',
  sessionName: '<b>whack-1-reviewer</b>',
  createdAt: '2026-01-02T03:04:05Z',
};

const open = (sessions: Session[], sessionsFailed = false) => {
  render(
    <DeletionProvider>
      <TaskItem
        task={task}
        onUpdate={() => {}}
        sessions={sessions}
        sessionsFailed={sessionsFailed}
      />
    </DeletionProvider>,
  );
  fireEvent.mouseDown(screen.getByRole('tab', { name: `Sessions (${sessions.length})` }), {
    button: 0,
  });
};

const clipboard = (writeText?: () => Promise<void>) =>
  Object.defineProperty(navigator, 'clipboard', {
    value: writeText && { writeText },
    configurable: true,
  });

describe('TaskItem sessions', () => {
  afterEach(() => clipboard());

  it('shows who holds each role, with agent text as plain text', () => {
    open([coder, reviewer]);

    const [first, second] = screen.getAllByRole('listitem').map((li) => li.textContent);
    expect(first).toContain('coder-id');
    expect(first).toContain('Folder: /repo');
    expect(first).toContain('Holds the role since');
    expect(second).toContain('<b>whack-1-reviewer</b>');
    // No folder was recorded, so no line for one.
    expect(second).not.toContain('Folder');
  });

  it('says when the list may be out of date', () => {
    open([coder], true);
    expect(screen.getByText("Couldn't refresh sessions.")).toBeTruthy();
  });

  it('copies the bare session ID', async () => {
    const writeText = vi.fn(() => Promise.resolve());
    clipboard(writeText);
    open([coder]);

    fireEvent.click(screen.getByRole('button', { name: 'Copy session ID' }));

    expect(writeText).toHaveBeenCalledWith('coder-id');
    await waitFor(() => expect(screen.getByText('Copied')).toBeTruthy());
  });

  it('says when copying fails', async () => {
    clipboard(() => Promise.reject(new Error('denied')));
    open([coder]);

    fireEvent.click(screen.getByRole('button', { name: 'Copy session ID' }));

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain("Couldn't copy"));
  });

  it('offers no copy button without a clipboard', () => {
    clipboard();
    open([coder]);

    expect(screen.queryByRole('button', { name: 'Copy session ID' })).toBeNull();
    expect(screen.getByText('coder-id')).toBeTruthy();
  });
});
