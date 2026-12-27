/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/preact';
import { TaskList } from './TaskList';
import { matchesFilter, NO_FILTER } from './TaskFilters';
import { DeletionProvider, DELETION_DURATION } from '../contexts/DeletionContext';
import type { Task, TaskEvent } from '../types';

vi.mock('./CreateTaskDialog', () => ({ CreateTaskDialog: () => <div /> }));
vi.mock('./CrewSettingsDialog', () => ({ CrewSettingsDialog: () => <div /> }));
vi.mock('./CleanupTasksDialog', () => ({ CleanupTasksDialog: () => <div /> }));
vi.mock('./TaskStatusBadge', () => ({ TaskStatusBadge: () => <div /> }));
vi.mock('./TaskTypeBadge', () => ({ TaskTypeBadge: () => <div /> }));
// The real popover does not render under jsdom.
vi.mock('./ui/Popover', async () => {
  const { useState } = await import('preact/hooks');
  return {
    Popover: ({ trigger, children }: { trigger: unknown; children: unknown }) => {
      const [open, setOpen] = useState(false);
      return (
        <div>
          <div onClick={() => setOpen(!open)}>{trigger}</div>
          {open && <div>{children}</div>}
        </div>
      );
    },
  };
});
vi.mock('./ui/Markdown', () => ({
  Markdown: ({ content }: { content: string }) => <div>{content}</div>,
}));

const tasks: Task[] = [
  { id: 1, projectId: 1, name: 'Add export', description: 'CSV', type: 'feat', status: 'review' },
  { id: 2, projectId: 1, name: 'Fix crash', description: 'On save', type: 'bug', status: 'closed' },
];

const search = (value: string) =>
  fireEvent.input(screen.getByRole('searchbox', { name: 'Search tasks' }), { target: { value } });

const isShown = (name: string) => !screen.getByText(name).closest('[hidden]');

const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

async function renderList() {
  render(
    <DeletionProvider>
      <TaskList projectId={1} />
    </DeletionProvider>,
  );
  await screen.findByText('Add export');
}

describe('matchesFilter', () => {
  const [task] = tasks;

  it.each(['EXPORT', 'csv', '#1', '  export  ', ''])('matches the query %j', (query) => {
    expect(matchesFilter(task, { ...NO_FILTER, query })).toBe(true);
  });

  it('requires the query, a status and a type to all match', () => {
    const filter = { query: 'export', statuses: ['review', 'closed'], types: ['feat'] };
    expect(matchesFilter(task, filter)).toBe(true);
    expect(matchesFilter(task, { ...filter, query: 'crash' })).toBe(false);
    expect(matchesFilter(task, { ...filter, statuses: ['closed'] })).toBe(false);
    expect(matchesFilter(task, { ...filter, types: ['bug'] })).toBe(false);
  });
});

describe('TaskList filtering', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve(tasks) }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    vi.restoreAllMocks();
    sessionStorage.clear();
  });

  it('hides tasks that do not match and counts those shown', async () => {
    await renderList();

    search('crash');

    expect(isShown('Fix crash')).toBe(true);
    expect(isShown('Add export')).toBe(false);
    expect(screen.getByRole('heading', { name: 'Tasks (1 of 2)' })).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('1 of 2 tasks shown');
  });

  it('filters by status and type chips', async () => {
    await renderList();
    click('Filter');

    click('CLOSED: Status');
    expect(isShown('Add export')).toBe(false);

    click('feat: Type');
    expect(screen.getByText('No matching tasks.')).toBeInTheDocument();
  });

  it('lists the chosen filters, and removes them one at a time', async () => {
    await renderList();
    click('Filter');
    click('feat: Type');
    click('REVIEW: Status');
    click('CLOSED: Status');
    click('Filter');

    const chips = () =>
      screen.queryAllByRole('button', { name: /^Remove filter/ }).map((chip) => chip.textContent);
    expect(chips()).toEqual(['REVIEW', 'CLOSED', 'feat']);

    // The last chip hands the focus back, any other one forward.
    click('Remove filter: feat');
    expect(screen.getByRole('button', { name: 'Remove filter: CLOSED' })).toHaveFocus();

    click('Remove filter: REVIEW');
    expect(chips()).toEqual(['CLOSED']);
    expect(screen.getByRole('button', { name: 'Remove filter: CLOSED' })).toHaveFocus();
    expect(isShown('Add export')).toBe(false);

    click('Remove filter: CLOSED');
    expect(isShown('Add export')).toBe(true);
    expect(screen.getByRole('searchbox')).toHaveFocus();
    expect(isShown('Fix crash')).toBe(true);
  });

  it('clears every filter and moves the focus to the search box', async () => {
    await renderList();
    search('nothing');
    // The search box has its own clear button: no row for it alone.
    expect(screen.queryByRole('button', { name: 'Clear filters' })).not.toBeInTheDocument();
    click('Filter');
    click('CLOSED: Status');
    click('Filter');

    click('Clear filters');

    expect(isShown('Add export')).toBe(true);
    expect(isShown('Fix crash')).toBe(true);
    expect(screen.getByRole('searchbox')).toHaveFocus();
    expect(screen.queryByRole('button', { name: /^Remove filter/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Clear filters' })).not.toBeInTheDocument();
  });

  it('keeps a card being edited, with its draft, until the edit ends', async () => {
    await renderList();
    fireEvent.click(screen.getAllByRole('button', { name: 'Edit task' })[0]);
    fireEvent.input(screen.getByPlaceholderText('Task name'), { target: { value: 'Draft' } });

    search('crash');
    const draft = screen.getByPlaceholderText('Task name');
    expect(draft).toHaveValue('Draft');
    expect(draft.closest('[hidden]')).toBeNull();

    // Ending the edit lets the filter apply.
    fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }));
    await waitFor(() => expect(isShown('Add export')).toBe(false));
  });

  it('keeps a task pending deletion, so it can be undone', async () => {
    await renderList();
    fireEvent.click(screen.getAllByRole('button', { name: 'Delete task' })[0]);

    search('crash');

    expect(isShown('Add export')).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Undo delete' }));
    await waitFor(() => expect(isShown('Add export')).toBe(false));
  });

  it('keeps a task whose deletion failed without a reason', async () => {
    await renderList();
    vi.mocked(fetch).mockResolvedValue(new Response('', { status: 500 }));
    vi.useFakeTimers();
    fireEvent.click(screen.getAllByRole('button', { name: 'Delete task' })[0]);
    await vi.advanceTimersByTimeAsync(DELETION_DURATION);
    vi.useRealTimers();
    await screen.findByRole('alert');

    search('crash');

    expect(isShown('Add export')).toBe(true);
  });

  it('measures a description again once its card is shown', async () => {
    // As in a browser, a hidden element has no size.
    const height = (size: number) =>
      function (this: HTMLElement) {
        return this.closest('[hidden]') ? 0 : size;
      };
    let contentHeight = 10;
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return height(contentHeight).call(this);
    });
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(height(10));
    const view = (taskEvents?: TaskEvent[]) => (
      <DeletionProvider>
        <TaskList projectId={1} taskEvents={taskEvents} />
      </DeletionProvider>
    );
    const { rerender } = render(view());
    await screen.findByText('Add export');
    search('crash');

    // The description grows while its card is filtered out.
    contentHeight = 100;
    vi.mocked(fetch).mockResolvedValue(
      new Response(JSON.stringify({ ...tasks[0], description: 'Much longer' })),
    );
    rerender(view([{ projectId: 1, taskId: 1, operation: 'update' }]));
    await screen.findByText('Much longer');
    // Effects run after the paint: let the hidden card take its measure first.
    await new Promise((resolve) => setTimeout(resolve, 100));
    search('');

    expect(await screen.findByRole('button', { name: 'Expand description' })).toBeInTheDocument();
  });

  it('drops the filter when the last task goes', async () => {
    const view = (taskEvents?: TaskEvent[]) => (
      <DeletionProvider>
        <TaskList projectId={1} taskEvents={taskEvents} />
      </DeletionProvider>
    );
    const { rerender } = render(view());
    await screen.findByText('Add export');
    search('crash');

    rerender(view(tasks.map((t) => ({ projectId: 1, taskId: t.id, operation: 'delete' }))));

    await screen.findByText('No tasks found.');
    await waitFor(() =>
      expect(JSON.parse(sessionStorage.getItem('whack-task-filter-1')!)).toEqual(NO_FILTER),
    );
    expect(screen.getByRole('heading', { name: 'Tasks (0)' })).toBeInTheDocument();
    expect(screen.getByRole('status').textContent).toBe('');
  });

  const searchbox = () => screen.getByRole('searchbox', { name: 'Search tasks' });
  const key = 'whack-task-filter-1';
  const save = (filter: unknown) => sessionStorage.setItem(key, JSON.stringify(filter));

  it('restores the filter when the list is mounted again', async () => {
    await renderList();
    search('crash');
    click('Filter');
    click('CLOSED: Status');
    click('feat: Type');
    cleanup();

    await renderList();

    expect(searchbox()).toHaveValue('crash');
    expect(screen.getByRole('button', { name: 'Remove filter: CLOSED' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Remove filter: feat' })).toBeInTheDocument();
    expect(isShown('Add export')).toBe(false);
  });

  it('keeps one filter for each project', async () => {
    save({ ...NO_FILTER, query: 'crash' });

    render(
      <DeletionProvider>
        <TaskList projectId={2} />
      </DeletionProvider>,
    );
    await screen.findByText('Add export');

    expect(searchbox()).toHaveValue('');
  });

  it('does not bring back a cleared filter', async () => {
    save({ ...NO_FILTER, statuses: ['closed'] });
    await renderList();
    click('Clear filters');
    cleanup();

    await renderList();

    expect(isShown('Add export')).toBe(true);
  });

  it.each(['not json', 'null', '{"query":7,"statuses":"closed","types":["nope"]}'])(
    'shows every task for the stored value %s',
    async (stored) => {
      sessionStorage.setItem(key, stored);

      await renderList();

      expect(isShown('Add export')).toBe(true);
      expect(isShown('Fix crash')).toBe(true);
      expect(screen.getByRole('heading', { name: 'Tasks (2)' })).toBeInTheDocument();
    },
  );

  it('keeps the saved filter when the tasks fail to load', async () => {
    save({ ...NO_FILTER, query: 'crash' });
    vi.mocked(fetch).mockResolvedValue(new Response('', { status: 500 }));
    vi.spyOn(console, 'error').mockImplementation(() => {});

    render(
      <DeletionProvider>
        <TaskList projectId={1} />
      </DeletionProvider>,
    );
    await screen.findByText(/Failed to load tasks/);
    // Effects run after the paint.
    await new Promise((resolve) => setTimeout(resolve, 100));

    expect(JSON.parse(sessionStorage.getItem(key)!).query).toBe('crash');
  });

  it('works when storage is blocked', async () => {
    const blocked = () => {
      throw new DOMException('blocked', 'SecurityError');
    };
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    await renderList();

    search('crash');

    expect(isShown('Add export')).toBe(false);
  });
});
