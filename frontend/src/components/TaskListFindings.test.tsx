/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor, fireEvent, act } from '@testing-library/preact';
import { TaskList } from './TaskList';
import { DeletionProvider } from '../contexts/DeletionContext';
import { RETRY_MS } from '../hooks/retry';
import type { Finding, FindingSummary, Task, TaskEvent } from '../types';

vi.mock('./CreateTaskDialog', () => ({ CreateTaskDialog: () => <div /> }));
vi.mock('./CrewSettingsDialog', () => ({ CrewSettingsDialog: () => <div /> }));

const task: Task = {
  id: 7,
  projectId: 1,
  name: 'Reviewed task',
  description: 'The description',
  type: 'feat',
  status: 'review',
};

const finding: Finding = {
  id: 'B1',
  kind: 'blocker',
  owner: 'reviewer',
  assignee: 'coder',
  fromUser: false,
  where: '',
  what: 'It breaks',
  state: 'open',
};

describe('TaskList findings', () => {
  let summaries: FindingSummary[];
  let findings: Finding[];
  let countsFail: boolean;

  beforeEach(() => {
    summaries = [{ taskId: 7, notClosed: 1, needsUser: 0 }];
    findings = [finding];
    countsFail = false;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const data = url.startsWith('/api/findings')
          ? summaries
          : url.endsWith('/findings')
            ? findings
            : [task];
        const ok = !(countsFail && url.startsWith('/api/findings'));
        return { ok, status: ok ? 200 : 500, json: async () => data };
      }),
    );
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const list = (findingEvents?: TaskEvent[]) => (
    <DeletionProvider>
      <TaskList projectId={1} findingEvents={findingEvents} />
    </DeletionProvider>
  );

  const openFindings = async () => {
    const tab = await screen.findByRole('tab', { name: /Findings/ });
    fireEvent.mouseDown(tab, { button: 0 });
    await screen.findByText('B1');
  };

  it('shows no tabs on a task without findings', async () => {
    summaries = [];
    render(list());

    await screen.findByText('Reviewed task');
    expect(screen.queryByRole('tab')).toBeNull();
  });

  it('opens on the description and shows the findings in their tab', async () => {
    render(list());
    await screen.findByRole('tab', { name: 'Findings (1)' });
    expect(screen.getByText('The description')).toBeTruthy();

    await openFindings();
    expect(screen.queryByText('The description')).toBeNull();
  });

  it('leaves a finding open across a switch of tabs and an edit', async () => {
    render(list());
    await openFindings();
    fireEvent.click(screen.getByRole('button', { name: /B1/ }));
    const isOpen = () =>
      screen.getByRole('button', { name: /B1/ }).getAttribute('aria-expanded') === 'true';

    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Description' }), { button: 0 });
    await openFindings();
    expect(isOpen()).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }));
    await openFindings();
    expect(isOpen()).toBe(true);
  });

  it('refetches when the findings of the task change', async () => {
    const { rerender } = render(list());
    await openFindings();

    summaries = [{ taskId: 7, notClosed: 2, needsUser: 1 }];
    findings = [finding, { ...finding, id: 'Q1', kind: 'question', userQuestion: 'Which?' }];
    rerender(list([{ projectId: 1, taskId: 7, operation: 'update' }]));

    await screen.findByText('Q1');
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: /Findings \(2\).*1 waiting on you/ })).toBeTruthy(),
    );
  });

  it('goes back to the description to edit, without tabs', async () => {
    render(list());
    await openFindings();

    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    expect(screen.queryByRole('tab')).toBeNull();
    expect(screen.getByDisplayValue('The description')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }));
    expect(screen.getByRole('tab', { name: 'Description' }).getAttribute('aria-selected')).toBe(
      'true',
    );
  });

  it('says so when the counts cannot be loaded at all', async () => {
    countsFail = true;
    render(list());

    await screen.findByText("Couldn't load findings.");
    expect(screen.queryByRole('tab')).toBeNull();
  });

  it('keeps the counts shown when they cannot be refreshed', async () => {
    const { rerender } = render(list());
    await screen.findByRole('tab', { name: 'Findings (1)' });

    countsFail = true;
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    rerender(list([{ projectId: 1, taskId: 7, operation: 'update' }]));
    await waitFor(() => expect(error).toHaveBeenCalled());

    expect(screen.getByRole('tab', { name: 'Findings (1)' })).toBeTruthy();
    expect(screen.queryByText("Couldn't load findings.")).toBeNull();
    error.mockRestore();
  });

  it('tries again until the counts load', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    countsFail = true;
    render(list());
    await screen.findByText("Couldn't load findings.");

    countsFail = false;
    await act(() => vi.advanceTimersByTimeAsync(RETRY_MS));
    await screen.findByRole('tab', { name: 'Findings (1)' });
    expect(screen.queryByText("Couldn't load findings.")).toBeNull();
    error.mockRestore();
  });
});
