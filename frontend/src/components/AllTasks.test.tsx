/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/preact';
import { AllTasks } from './AllTasks';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Task } from '../types';

vi.mock('./CreateTaskDialog', () => ({ CreateTaskDialog: () => <div /> }));
vi.mock('./CrewSettingsDialog', () => ({ CrewSettingsDialog: () => <div /> }));
vi.mock('./CleanupTasksDialog', () => ({ CleanupTasksDialog: () => <div /> }));
vi.mock('./TaskStatusBadge', () => ({ TaskStatusBadge: () => <div /> }));
vi.mock('./TaskTypeBadge', () => ({ TaskTypeBadge: () => <div /> }));
vi.mock('./ui/Markdown', () => ({
  Markdown: ({ content }: { content: string }) => <div>{content}</div>,
}));

const task = (id: number, projectId: number, name: string): Task => ({
  id,
  projectId,
  name,
  description: '',
  type: 'feat',
  status: 'review',
});

const projects = [
  { id: 1, name: 'Alpha' },
  { id: 2, name: 'Beta' },
  { id: 3, name: 'Empty' },
];

let tasksByProject: Record<string, Task[] | undefined>;

const search = (value: string) =>
  fireEvent.input(screen.getByRole('searchbox', { name: 'Search tasks' }), { target: { value } });

const heading = (name: string) => screen.getByRole('heading', { name, hidden: true });

const isShown = (element: HTMLElement) => !element.closest('[hidden]');

const renderAll = () =>
  render(
    <DeletionProvider>
      <AllTasks projects={projects} />
    </DeletionProvider>,
  );

describe('AllTasks', () => {
  beforeEach(() => {
    tasksByProject = { 1: [task(1, 1, 'Add export')], 2: [task(2, 2, 'Fix crash')], 3: [] };
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        const [path, query] = url.split('?projectId=');
        const tasks = tasksByProject[query];
        return Promise.resolve({
          ok: path !== '/api/tasks' || tasks !== undefined,
          json: () => Promise.resolve(path === '/api/tasks' ? tasks : []),
        });
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    sessionStorage.clear();
  });

  it('groups tasks by project, leaving out a project with none', async () => {
    renderAll();

    await screen.findByText('Add export');
    expect(isShown(heading('Alpha (1)'))).toBe(true);
    expect(isShown(heading('Beta (1)'))).toBe(true);
    expect(isShown(heading('Empty (0)'))).toBe(false);
  });

  it('applies one filter to every project', async () => {
    renderAll();
    await screen.findByText('Fix crash');

    await screen.findByRole('searchbox');
    search('crash');

    expect(isShown(heading('Alpha (0 of 1)'))).toBe(false);
    expect(isShown(heading('Beta (1 of 1)'))).toBe(true);
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('1 of 2 tasks shown'));

    search('nothing');

    await screen.findByText('No matching tasks.');
  });

  it('starts from its own saved filter', async () => {
    sessionStorage.setItem('whack-task-filter-all', JSON.stringify({ query: 'crash' }));
    renderAll();

    await screen.findByText('Fix crash');
    expect(await screen.findByRole('searchbox')).toHaveValue('crash');
    expect(isShown(screen.getByText('Add export'))).toBe(false);
  });

  it('shows a group hidden by the filter once it has a new task', async () => {
    const view = renderAll();
    await screen.findByRole('searchbox');
    search('export');
    expect(isShown(heading('Beta (0 of 1)'))).toBe(false);

    view.rerender(
      <DeletionProvider>
        <AllTasks
          projects={projects}
          taskEvents={[{ projectId: 2, taskId: 3, operation: 'create' }]}
        />
      </DeletionProvider>,
    );

    const refresh = await screen.findByRole('button', { name: /1 new task available/ });
    expect(isShown(refresh)).toBe(true);
    expect(isShown(heading('Beta (0 of 1)'))).toBe(true);
  });

  it('names a project whose tasks failed to load', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    tasksByProject[2] = undefined;
    renderAll();

    await screen.findByText('Failed to load tasks. Please refresh.');
    expect(isShown(heading('Beta'))).toBe(true);
    expect(screen.queryByText('No tasks found.')).not.toBeInTheDocument();
  });

  it('says when no project has a task', async () => {
    tasksByProject = { 1: [], 2: [], 3: [] };
    renderAll();

    await screen.findByText('No tasks found.');
    expect(screen.queryByRole('searchbox')).not.toBeInTheDocument();
  });
});
