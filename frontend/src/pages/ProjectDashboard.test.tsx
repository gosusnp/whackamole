/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor, act } from '@testing-library/preact';
import { ProjectDashboard } from './ProjectDashboard';
import { DeletionProvider, useDeletion } from '../contexts/DeletionContext';
import type { ComponentChildren } from 'preact';

vi.mock('../components/TaskList', () => ({
  // Stands in for a task card too: it deletes task 7 and leaves at once.
  TaskList: ({ projectId }: { projectId: number }) => {
    const { startDeletion, commitProject } = useDeletion();
    return (
      <div data-testid="task-list" data-project-id={projectId}>
        <button
          onClick={() => {
            startDeletion(7, projectId);
            commitProject(projectId);
          }}
        >
          Delete 7
        </button>
      </div>
    );
  },
}));

vi.mock('../components/ui/Tabs', () => ({
  Tabs: ({
    items,
    onValueChange,
    value,
  }: {
    items: { id: string; label: string; content: unknown; notificationCount?: number }[];
    onValueChange?: (id: string) => void;
    value?: string;
  }) => (
    <div>
      {items.map((item) => (
        <button
          key={item.id}
          role="tab"
          onClick={() => onValueChange?.(item.id)}
          aria-selected={value === item.id}
        >
          {item.label}
          {item.notificationCount ? ` (${item.notificationCount})` : ''}
        </button>
      ))}
      {items.map(
        (item) => item.id === value && <div key={item.id}>{item.content as ComponentChildren}</div>,
      )}
    </div>
  ),
}));

vi.mock('../components/CreateProjectDialog', () => ({
  CreateProjectDialog: () => <div data-testid="create-project-dialog" />,
}));

vi.mock('../components/ConfigDialog', () => ({
  ConfigDialog: () => <div data-testid="config-dialog" />,
}));

vi.mock('../components/ui/Dialog', () => ({
  Dialog: ({ children, open }: { children: ComponentChildren; open: boolean }) =>
    open ? <div data-testid="dialog">{children}</div> : null,
}));

vi.mock('../components/WhacAMole', () => ({
  WhacAMole: () => <div data-testid="whac-a-mole" />,
}));

vi.mock('../hooks/useHistoryPolling', () => ({
  useHistoryPolling: vi.fn(),
}));

import { useHistoryPolling } from '../hooks/useHistoryPolling';

vi.mock('../components/AllTasks', () => ({ AllTasks: () => <div /> }));

const mockProjects = [
  { id: 1, name: 'Alpha', key: 'alpha' },
  { id: 2, name: 'Beta', key: 'beta' },
];

const renderDashboard = () =>
  render(
    <DeletionProvider>
      <ProjectDashboard />
    </DeletionProvider>,
  );

describe('ProjectDashboard', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it('shows loading state initially', () => {
    mockFetch.mockReturnValue(new Promise(() => {}));
    renderDashboard();
    expect(screen.getByText('Loading projects...')).toBeInTheDocument();
  });

  it('renders a tab for each project', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(mockProjects),
    });

    renderDashboard();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Alpha' })).toBeInTheDocument();
      expect(screen.getByRole('tab', { name: 'Beta' })).toBeInTheDocument();
    });
  });

  it('shows empty state when no projects exist', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve([]),
    });

    renderDashboard();
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });

    expect(screen.getByText(/No projects found/)).toBeInTheDocument();
    expect(screen.getByTestId('create-project-dialog')).toBeInTheDocument();
  });

  it('shows error state when fetch rejects', async () => {
    mockFetch.mockRejectedValue(new Error('Network error'));

    renderDashboard();
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });

    expect(screen.getByText(/failed to load/i)).toBeInTheDocument();
  });

  it('shows error when response is not ok', async () => {
    mockFetch.mockResolvedValue({ ok: false });

    renderDashboard();
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });

    expect(screen.getByText(/failed to load/i)).toBeInTheDocument();
  });

  it('initializes selected project from localStorage', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(mockProjects),
    });
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation((key) => {
      if (key === 'whack-last-project-id') return '2';
      return null;
    });

    renderDashboard();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Beta' })).toHaveAttribute('aria-selected', 'true');
    });
  });

  it('saves selected project to localStorage on change', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(mockProjects),
    });
    const setItemSpy = vi.spyOn(Storage.prototype, 'setItem');

    renderDashboard();

    await waitFor(() => screen.getByRole('tab', { name: 'Beta' }));
    act(() => {
      screen.getByRole('tab', { name: 'Beta' }).click();
    });

    expect(setItemSpy).toHaveBeenCalledWith('whack-last-project-id', '2');
  });

  it('updates notifications for other projects via useHistoryPolling', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(mockProjects),
    });

    let capturedOnNotification: (pid: number, taskId: number, operation: string) => void = () => {};
    vi.mocked(useHistoryPolling).mockImplementation((_sid, _ote, _ope, onNotification) => {
      capturedOnNotification = onNotification;
    });

    renderDashboard();

    await waitFor(() => expect(screen.getByRole('tab', { name: 'Alpha' })).toBeInTheDocument());

    // Trigger notification manually via captured callback
    act(() => {
      capturedOnNotification(2, 10, 'update');
    });

    // Check if notification badge is rendered (as text in our mock)
    expect(screen.getByRole('tab', { name: 'Beta (1)' })).toBeInTheDocument();
  });
  it('does not badge a project for the deletions this page sent', async () => {
    mockFetch.mockResolvedValue({ ok: true, json: () => Promise.resolve(mockProjects) });
    let notify: (pid: number, taskId: number, operation: string) => void = () => {};
    vi.mocked(useHistoryPolling).mockImplementation((_sid, _ote, _ope, onNotification) => {
      notify = onNotification;
    });
    renderDashboard();
    await waitFor(() => screen.getByText('Delete 7'));

    await act(async () => {
      screen.getByText('Delete 7').click();
    });
    act(() => notify(2, 7, 'delete'));
    expect(screen.getByRole('tab', { name: 'Beta' })).toBeInTheDocument();

    // Someone else's deletion still counts.
    act(() => notify(2, 8, 'delete'));
    expect(screen.getByRole('tab', { name: 'Beta (1)' })).toBeInTheDocument();
  });

  it('stays on All projects when the projects are refreshed', async () => {
    mockFetch.mockResolvedValue({ ok: true, json: () => Promise.resolve(mockProjects) });
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation((key) =>
      key === 'whack-last-project-id' ? 'all' : null,
    );
    let refresh = () => {};
    vi.mocked(useHistoryPolling).mockImplementation((_sid, _ote, onProjectEvent) => {
      refresh = onProjectEvent;
    });
    renderDashboard();
    await waitFor(() => screen.getByRole('tab', { name: 'All projects' }));

    await act(async () => refresh());

    expect(screen.getByRole('tab', { name: 'All projects' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
  });

  it('keeps the view when a refresh of the projects fails', async () => {
    mockFetch.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve(mockProjects) });
    let refresh = () => {};
    vi.mocked(useHistoryPolling).mockImplementation((_sid, _ote, onProjectEvent) => {
      refresh = onProjectEvent;
    });
    renderDashboard();
    await waitFor(() => screen.getByRole('tab', { name: 'Alpha' }));

    mockFetch.mockRejectedValue(new Error('Network error'));
    await act(async () => refresh());

    expect(screen.getByRole('tab', { name: 'Alpha' })).toBeInTheDocument();

    // A later success forgets the error: with no project left, the empty state shows.
    mockFetch.mockResolvedValue({ ok: true, json: () => Promise.resolve([]) });
    await act(async () => refresh());

    await waitFor(() => expect(screen.getByText(/No projects found/)).toBeInTheDocument());
  });
});
