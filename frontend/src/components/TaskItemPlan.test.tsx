/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { render, screen, fireEvent } from '@testing-library/preact';
import { describe, it, expect, vi, afterEach } from 'vitest';
import { TaskItem } from './TaskItem';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Task, FindingSummary } from '../types';

const base: Task = {
  id: 1,
  projectId: 1,
  name: 'Task',
  description: 'The ask',
  type: 'feat',
  status: 'inProgress',
};

const planned: Task = {
  ...base,
  steps: [
    { number: 1, title: 'Store', status: 'done' },
    { number: 2, title: 'UI', status: 'doing' },
  ],
  agents: [
    { role: 'reviewer', review: 'done' },
    { role: 'architect', topic: '<b>data model</b>', review: 'expected' },
  ],
};

const item = (task: Task, findingSummary?: FindingSummary) => (
  <DeletionProvider>
    <TaskItem task={task} onUpdate={() => {}} findingSummary={findingSummary} />
  </DeletionProvider>
);

const openPlan = () =>
  fireEvent.mouseDown(screen.getByRole('tab', { name: /Plan/ }), { button: 0 });

describe('TaskItem plan', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('has no tabs for a task without a plan or findings', () => {
    render(item(base));
    expect(screen.queryByRole('tab')).toBeNull();
  });

  it('shows the steps and the agents, with agent text as plain text', () => {
    render(item(planned));
    // Progress is readable without opening the tab.
    expect(screen.getByRole('tab', { name: 'Plan (1 of 2 steps)' })).toBeTruthy();
    openPlan();

    const steps = screen.getAllByRole('listitem').map((li) => li.textContent);
    expect(steps.slice(0, 2)).toEqual(['done:Store', 'in progress:UI']);
    expect(screen.getByText('Consulted: <b>data model</b>')).toBeTruthy();
    expect(screen.getByText('Review: done')).toBeTruthy();
  });

  it('counts the unclosed findings of a finished review', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => [
          { id: 'B1', owner: 'reviewer', state: 'fixed' },
          { id: 'N1', owner: 'reviewer', state: 'closed' },
          { id: 'N2', owner: 'ux', state: 'open' },
        ],
      }),
    );
    render(item(planned, { taskId: 1, notClosed: 2, needsUser: 0 }));
    openPlan();

    expect(await screen.findByText('Review: done, 1 unclosed finding')).toBeTruthy();
  });

  it('says when a finished review cannot be checked against its findings', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 500 }));
    vi.spyOn(console, 'error').mockImplementation(() => {});
    render(item(planned, { taskId: 1, notClosed: 2, needsUser: 0 }));
    openPlan();

    expect(await screen.findByText("Couldn't load findings.")).toBeTruthy();
  });

  it('counts a single step as one', () => {
    render(item({ ...base, steps: [{ number: 1, title: 'Only', status: 'doing' }] }));
    expect(screen.getByRole('tab', { name: 'Plan (0 of 1 step)' })).toBeTruthy();
  });

  it('goes back to the description when the plan is emptied', () => {
    const { rerender } = render(item(planned));
    openPlan();
    rerender(item(base));

    expect(screen.queryByRole('tab')).toBeNull();
    expect(screen.getByText('The ask')).toBeTruthy();
  });
});
