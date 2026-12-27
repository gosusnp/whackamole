/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/preact';
import { TaskItem } from './TaskItem';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Task } from '../types';

vi.mock('./TaskStatusBadge', () => ({
  TaskStatusBadge: ({
    task,
    onFailure,
  }: {
    task: Task;
    onFailure: (reason: string | undefined) => void;
  }) => (
    <div data-testid="status-badge">
      {task.status}
      <button onClick={() => onFailure('nope')}>fail status</button>
      <button onClick={() => onFailure(undefined)}>retry status</button>
    </div>
  ),
}));

vi.mock('./TaskTypeBadge', () => ({
  TaskTypeBadge: ({
    task,
    onFailure,
  }: {
    task: Task;
    onFailure: (reason: string | undefined) => void;
  }) => (
    <div data-testid="type-badge">
      {task.type}
      <button onClick={() => onFailure('nope')}>fail type</button>
      <button onClick={() => onFailure(undefined)}>retry type</button>
    </div>
  ),
}));

vi.mock('./ui/Markdown', () => ({
  Markdown: ({ content }: { content: string }) => <div data-testid="markdown">{content}</div>,
}));

const mockTask: Task = {
  id: 1,
  projectId: 1,
  name: 'Test task',
  description: 'Some description',
  type: 'feat',
  status: 'notStarted',
};

const renderTask = (
  props: {
    task?: Task;
    onUpdate?: (taskId: number, updates: Partial<Task>) => void;
  } = {},
) => {
  const { task = mockTask, onUpdate = vi.fn() } = props;
  return render(
    <DeletionProvider>
      <TaskItem task={task} onUpdate={onUpdate} />
    </DeletionProvider>,
  );
};

describe('TaskItem', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    // A save answers with the task as stored: by default, what was sent.
    mockFetch.mockImplementation((_url, init) =>
      Promise.resolve({
        ok: true,
        json: () => Promise.resolve({ ...mockTask, ...JSON.parse(init?.body ?? '{}') }),
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it('renders the task name', () => {
    renderTask();
    expect(screen.getByText('Test task')).toBeInTheDocument();
  });

  it('renders the task description', () => {
    renderTask();
    expect(screen.getByTestId('markdown')).toHaveTextContent('Some description');
  });

  it('shows placeholder when description is empty', () => {
    const task = { ...mockTask, description: '' };
    renderTask({ task });
    expect(screen.getByText('No description provided.')).toBeInTheDocument();
  });

  it('shows the edit and delete buttons, but not expand if no overflow', () => {
    renderTask();
    expect(screen.queryByRole('button', { name: 'Expand description' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Edit task' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete task' })).toBeInTheDocument();
  });

  it('toggles expand/collapse when button is clicked (with overflow)', async () => {
    // Mock scrollHeight to be larger than clientHeight
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(200);
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(100);

    renderTask();

    // Use waitFor because overflow detection happens in useEffect
    const expandButton = await screen.findByRole('button', { name: 'Expand description' });

    // Check initial state (collapsed)
    const descriptionContainer = screen.getByTestId('markdown').parentElement;
    expect(descriptionContainer).toHaveClass('card-description-collapsed');

    // Click expand
    fireEvent.click(expandButton);
    expect(await screen.findByRole('button', { name: 'Collapse description' })).toBeInTheDocument();
    expect(descriptionContainer).not.toHaveClass('card-description-collapsed');

    // Click collapse
    fireEvent.click(screen.getByRole('button', { name: 'Collapse description' }));
    expect(await screen.findByRole('button', { name: 'Expand description' })).toBeInTheDocument();
    expect(descriptionContainer).toHaveClass('card-description-collapsed');

    vi.restoreAllMocks();
  });

  it('does not show expand button when description is empty', () => {
    const task = { ...mockTask, description: '' };
    renderTask({ task });
    expect(screen.queryByRole('button', { name: 'Expand description' })).toBeNull();
  });

  it('enters edit mode when edit button is clicked', () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    expect(screen.getByDisplayValue('Test task')).toBeInTheDocument();
    expect(screen.getByDisplayValue('Some description')).toBeInTheDocument();
  });

  it('shows save and cancel buttons in edit mode', () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    expect(screen.getByRole('button', { name: 'Save task' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel edit' })).toBeInTheDocument();
  });

  it('restores original values and exits edit mode on cancel', () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));

    fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: 'Changed name' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }));

    expect(screen.getByText('Test task')).toBeInTheDocument();
    expect(screen.queryByDisplayValue('Changed name')).toBeNull();
  });

  it('calls fetch and onUpdate when saved with changes', async () => {
    const onUpdate = vi.fn();
    renderTask({ onUpdate });
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));

    fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: 'Updated name' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save task' }));

    await waitFor(() => {
      expect(mockFetch).toHaveBeenCalledWith(
        `/api/tasks/${mockTask.id}`,
        expect.objectContaining({
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            name: 'Updated name',
            description: 'Some description',
          }),
        }),
      );
      // Verify no other fields like status or type are leaked into the body
      const lastCallBody = JSON.parse(mockFetch.mock.calls[0][1].body);
      expect(lastCallBody).not.toHaveProperty('status');
      expect(lastCallBody).not.toHaveProperty('type');
      expect(lastCallBody).not.toHaveProperty('id');

      expect(onUpdate).toHaveBeenCalledWith(mockTask.id, {
        name: 'Updated name',
        description: 'Some description',
      });
    });
  });

  it('takes the saved text from the server', async () => {
    const onUpdate = vi.fn();
    const saved = { name: 'a\\x1b', description: 'b\\x1b' };
    mockFetch.mockResolvedValue({ ok: true, json: () => Promise.resolve(saved) });
    renderTask({ onUpdate });
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: 'a\x1b' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save task' }));

    await waitFor(() => expect(onUpdate).toHaveBeenCalledWith(mockTask.id, saved));
    // Editing again starts from the saved text.
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    expect(screen.getByDisplayValue('a\\x1b')).toBeInTheDocument();
  });

  it('does not call fetch when saved with no changes', async () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save task' }));

    await waitFor(() => {
      expect(mockFetch).not.toHaveBeenCalled();
    });
  });

  it('shows inline validation error when name is cleared', () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));

    fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: '   ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save task' }));

    expect(screen.getByText('Task name cannot be empty')).toBeInTheDocument();
    expect(mockFetch).not.toHaveBeenCalled();
  });

  it('exits edit mode after successful save', async () => {
    renderTask();
    fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));

    fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: 'New name' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save task' }));

    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Save task' })).toBeNull();
    });
  });

  describe('Failed edits', () => {
    const refuse = (reason: string) =>
      mockFetch.mockResolvedValue({ ok: false, text: () => Promise.resolve(`${reason}\n`) });

    const saveDraft = () => {
      fireEvent.click(screen.getByRole('button', { name: 'Edit task' }));
      fireEvent.input(screen.getByDisplayValue('Test task'), { target: { value: 'Draft' } });
      fireEvent.click(screen.getByRole('button', { name: 'Save task' }));
    };

    it('says why a save was refused and keeps the draft', async () => {
      refuse('task not found: 1');
      const onUpdate = vi.fn();
      renderTask({ onUpdate });
      saveDraft();

      expect(await screen.findByRole('alert')).toHaveTextContent(
        "Couldn't save this task. task not found: 1",
      );
      expect(screen.getByDisplayValue('Draft')).toBeInTheDocument();
      expect(onUpdate).not.toHaveBeenCalled();

      fireEvent.click(screen.getByRole('button', { name: 'Cancel edit' }));
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('says so when the save does not get through', async () => {
      mockFetch.mockRejectedValue(new Error('offline'));
      renderTask();
      saveDraft();

      expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't save this task.");

      // Reverting the draft leaves nothing unsaved.
      fireEvent.input(screen.getByDisplayValue('Draft'), { target: { value: 'Test task' } });
      fireEvent.click(screen.getByRole('button', { name: 'Save task' }));
      await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
    });

    it.each(['status', 'type'])('says why a %s change failed, until the next attempt', (field) => {
      renderTask();
      fireEvent.click(screen.getByRole('button', { name: `fail ${field}` }));
      expect(screen.getByRole('alert')).toHaveTextContent(`Couldn't change the ${field}. nope`);

      fireEvent.click(screen.getByRole('button', { name: `retry ${field}` }));
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('keeps a card with a badge failure shown', () => {
      const onKeepShownChange = vi.fn();
      render(
        <DeletionProvider>
          <TaskItem task={mockTask} onUpdate={vi.fn()} onKeepShownChange={onKeepShownChange} />
        </DeletionProvider>,
      );
      fireEvent.click(screen.getByRole('button', { name: 'fail type' }));
      expect(onKeepShownChange).toHaveBeenLastCalledWith(mockTask.id, true);

      fireEvent.click(screen.getByRole('button', { name: 'retry type' }));
      expect(onKeepShownChange).toHaveBeenLastCalledWith(mockTask.id, false);
    });

    it('drops a badge failure only once its own field changes', () => {
      const card = (task: Task) => (
        <DeletionProvider>
          <TaskItem task={task} onUpdate={vi.fn()} />
        </DeletionProvider>
      );
      const { rerender } = render(card(mockTask));
      fireEvent.click(screen.getByRole('button', { name: 'fail status' }));
      fireEvent.click(screen.getByRole('button', { name: 'fail type' }));

      rerender(card({ ...mockTask, status: 'review' }));
      expect(screen.getByRole('alert')).toHaveTextContent("Couldn't change the type.");
    });
  });

  describe('Deletion', () => {
    beforeEach(() => {
      vi.useFakeTimers();
    });

    afterEach(() => {
      vi.useRealTimers();
    });

    it('shows undo button and progress bar when delete is clicked', () => {
      renderTask();
      fireEvent.click(screen.getByRole('button', { name: 'Delete task' }));

      expect(screen.getByRole('button', { name: 'Undo delete' })).toBeInTheDocument();
      expect(screen.getByRole('progressbar')).toBeInTheDocument();
    });

    it('cancels deletion when undo is clicked', () => {
      renderTask();
      fireEvent.click(screen.getByRole('button', { name: 'Delete task' }));
      fireEvent.click(screen.getByRole('button', { name: 'Undo delete' }));

      expect(screen.queryByRole('button', { name: 'Undo delete' })).toBeNull();
      expect(screen.queryByRole('progressbar')).toBeNull();
      expect(screen.getByRole('button', { name: 'Delete task' })).toBeInTheDocument();
    });

    it('sends the deletion after 10 seconds', async () => {
      renderTask();
      fireEvent.click(screen.getByRole('button', { name: 'Delete task' }));

      await act(async () => {
        vi.advanceTimersByTime(10000);
      });

      expect(mockFetch).toHaveBeenCalledWith(`/api/tasks/${mockTask.id}`, {
        method: 'DELETE',
        keepalive: true,
      });
    });

    it('says so on the card when the deletion is refused', async () => {
      const reason = 'cannot delete task 1: 2 finding(s) not closed';
      mockFetch.mockResolvedValue({ ok: false, text: () => Promise.resolve(`${reason}\n`) });
      renderTask();
      fireEvent.click(screen.getByRole('button', { name: 'Delete task' }));

      await act(async () => {
        await vi.advanceTimersByTimeAsync(10000);
      });

      expect(screen.getByRole('alert')).toHaveTextContent(`Couldn't delete this task. ${reason}`);
      expect(screen.getByRole('button', { name: 'Delete task' })).toBeInTheDocument();
    });
  });

  describe('Visual States', () => {
    it('applies recession class for completed tasks', () => {
      const completedTask = { ...mockTask, status: 'completed' as const };
      const { container } = renderTask({ task: completedTask });
      // The Card component applies classes to the outer div
      expect(container.firstChild).toHaveClass('card-recession');
    });

    it('applies recession class for closed tasks', () => {
      const closedTask = { ...mockTask, status: 'closed' as const };
      const { container } = renderTask({ task: closedTask });
      expect(container.firstChild).toHaveClass('card-recession');
    });

    it('does not apply recession class for active tasks', () => {
      const activeTask = { ...mockTask, status: 'inProgress' as const };
      const { container } = renderTask({ task: activeTask });
      expect(container.firstChild).not.toHaveClass('card-recession');
    });
  });
});
