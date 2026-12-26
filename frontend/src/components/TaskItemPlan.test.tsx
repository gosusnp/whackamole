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

  it('shows advice, steps and reviews in one list, with agent text as plain text', () => {
    render(item(planned));
    // Progress is readable without opening the tab.
    expect(screen.getByRole('tab', { name: 'Plan (2 of 4 steps)' })).toBeTruthy();
    openPlan();

    const steps = screen.getAllByRole('listitem').map((li) => li.textContent);
    expect(steps).toEqual([
      'note:Architecture advice: <b>data model</b>',
      'done:Store',
      'in progress:UI',
      'done:Code review',
      'to do:Architecture review',
    ]);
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

    // Counted without opening the tab: the review is not done yet.
    expect(await screen.findByRole('tab', { name: 'Plan (1 of 4 steps)' })).toBeTruthy();
    expect(screen.getByText('Code review · 1 unclosed finding')).toBeTruthy();
  });

  it('finishes a review once nothing is unclosed, without refetching', async () => {
    const fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => [{ id: 'B1', owner: 'reviewer', state: 'fixed' }],
    });
    vi.stubGlobal('fetch', fetch);
    const { rerender } = render(item(planned, { taskId: 1, notClosed: 1, needsUser: 0 }));
    expect(await screen.findByRole('tab', { name: 'Plan (1 of 4 steps)' })).toBeTruthy();
    // The last finding is closed while the description is shown.
    rerender(item(planned, { taskId: 1, notClosed: 0, needsUser: 0 }));
    expect(screen.getByRole('tab', { name: 'Plan (2 of 4 steps)' })).toBeTruthy();
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('shows a review that was asked for as in progress', () => {
    render(item({ ...base, agents: [{ role: 'ux', review: 'asked' }] }));
    openPlan();

    expect(screen.getByRole('listitem').textContent).toBe('in progress:UX review');
  });

  it('does not count advice as a step', () => {
    render(item({ ...base, agents: [{ role: 'ux', topic: 'wording' }] }));
    expect(screen.getByRole('tab', { name: 'Plan' })).toBeTruthy();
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
