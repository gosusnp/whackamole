/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, act } from '@testing-library/preact';
import { useHistoryPolling } from './useHistoryPolling';
import type { TaskEvent } from '../types';

function TestComponent({
  selectedProjectId,
  onTaskEvents,
  onProjectEvent,
  onNotification,
}: {
  selectedProjectId: string | undefined;
  onTaskEvents: (events: TaskEvent[]) => void;
  onProjectEvent: () => void;
  onNotification: (projectId: number) => void;
}) {
  useHistoryPolling(selectedProjectId, onTaskEvents, onProjectEvent, onNotification);
  return null;
}

describe('useHistoryPolling', () => {
  const mockFetch = vi.fn();
  const onTaskEvents = vi.fn();
  const onProjectEvent = vi.fn();
  const onNotification = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    vi.clearAllMocks();
  });

  it('polls history immediately and then every 5 seconds', async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve([]),
    });

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );

    // Initial immediate poll
    expect(mockFetch).toHaveBeenCalledWith('/api/history');

    mockFetch.mockClear();

    // Advance 5 seconds
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(mockFetch).toHaveBeenCalledWith('/api/history');
  });

  it('asks for what follows the last change seen', async () => {
    const change = { id: 7, objectType: 'project', objectId: 1, projectId: 1, operation: 'update' };
    mockFetch.mockResolvedValue({ ok: true, json: () => Promise.resolve([change]) });

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(mockFetch).toHaveBeenLastCalledWith('/api/history?afterHistoryId=7');
  });

  it('triggers onNotification for task events in other projects', async () => {
    const mockHistory = [
      {
        id: 1,
        createdAt: new Date().toISOString(),
        objectType: 'task',
        objectId: 10,
        projectId: 2,
        operation: 'update',
      },
    ];

    mockFetch
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve([]),
      }) // initial poll
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve(mockHistory),
      }); // second poll

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );

    // Advance 5 seconds
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onNotification).toHaveBeenCalledWith(2, 10, 'update');
    expect(onTaskEvents).not.toHaveBeenCalled();
  });

  it('raises no notification for changes made before the page loaded', async () => {
    const change = { id: 1, objectType: 'task', objectId: 10, projectId: 2, operation: 'update' };
    mockFetch
      .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve([change]) })
      .mockResolvedValue({
        ok: true,
        json: () => Promise.resolve([{ ...change, id: 2, objectId: 20 }]),
      });

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(onNotification).not.toHaveBeenCalled();

    // What follows is news.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onNotification.mock.calls).toEqual([[2, 20, 'update']]);
  });

  it('does not count a failed or discarded answer as the first poll', async () => {
    const change = { id: 1, objectType: 'task', objectId: 10, projectId: 3, operation: 'update' };
    const answer = { ok: true, json: () => Promise.resolve([change]) };
    let answerDiscarded: (value: typeof answer) => void = () => {};
    mockFetch
      .mockResolvedValueOnce({ ok: false })
      .mockReturnValueOnce(new Promise((resolve) => (answerDiscarded = resolve)))
      .mockResolvedValue(answer);
    vi.spyOn(console, 'error').mockImplementationOnce(() => {});
    const props = { onTaskEvents, onProjectEvent, onNotification };

    const { rerender } = render(<TestComponent selectedProjectId="1" {...props} />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    // Another tab is chosen while the second poll is in flight.
    rerender(<TestComponent selectedProjectId="2" {...props} />);
    await act(async () => {
      answerDiscarded(answer);
      await vi.advanceTimersByTimeAsync(5000);
    });

    // The third poll ran, and its answer was the first to count.
    expect(mockFetch).toHaveBeenCalledTimes(3);
    expect(onNotification).not.toHaveBeenCalled();
  });

  it('triggers onTaskEvent for task events in the selected project', async () => {
    const mockHistory = [
      {
        id: 1,
        createdAt: new Date().toISOString(),
        objectType: 'task',
        objectId: 10,
        projectId: 1,
        operation: 'update',
      },
    ];

    mockFetch
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve([]),
      }) // initial poll
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve(mockHistory),
      }); // second poll

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );

    // Advance 5 seconds
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onTaskEvents).toHaveBeenCalledWith([{ projectId: 1, taskId: 10, operation: 'update' }]);
    expect(onNotification).not.toHaveBeenCalled();
  });

  it('triggers onProjectEvent for project events', async () => {
    const mockHistory = [
      {
        id: 1,
        createdAt: new Date().toISOString(),
        objectType: 'project',
        objectId: 2,
        projectId: 2,
        operation: 'update',
      },
    ];

    mockFetch
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve([]),
      }) // initial poll
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve(mockHistory),
      }); // second poll

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );

    // Advance 5 seconds
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onProjectEvent).toHaveBeenCalled();
  });

  it('reports finding changes apart, for the project on screen only', async () => {
    const onFindingEvents = vi.fn();
    const change = { id: 1, objectType: 'finding', objectId: 5, projectId: 1, operation: 'update' };
    mockFetch
      .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve([]) })
      .mockResolvedValue({
        ok: true,
        json: async () => [change, { ...change, id: 2, objectId: 9, projectId: 2 }],
      });
    function Findings() {
      useHistoryPolling('1', onTaskEvents, onProjectEvent, onNotification, onFindingEvents);
      return null;
    }

    render(<Findings />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onFindingEvents).toHaveBeenCalledWith([
      { projectId: 1, taskId: 5, operation: 'update' },
    ]);
    expect(onTaskEvents).not.toHaveBeenCalled();
    expect(onNotification).not.toHaveBeenCalled();
  });

  it('reads a plan change on screen as a task update, with no notification', async () => {
    const change = { id: 1, objectType: 'plan', objectId: 5, projectId: 1, operation: 'update' };
    mockFetch
      .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve([]) })
      .mockResolvedValue({
        ok: true,
        json: async () => [change, { ...change, id: 2, objectId: 9, projectId: 2 }],
      });

    render(
      <TestComponent
        selectedProjectId="1"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onTaskEvents).toHaveBeenCalledWith([{ projectId: 1, taskId: 5, operation: 'update' }]);
    expect(onNotification).not.toHaveBeenCalled();
  });

  it('reports session changes apart from task changes, without notifications', async () => {
    const onSessionEvents = vi.fn();
    const update = (id: number, projectId: number) => ({
      id,
      objectType: 'session',
      objectId: 7,
      projectId,
      operation: 'update',
    });
    mockFetch
      .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve([]) })
      .mockResolvedValue({
        ok: true,
        json: () => Promise.resolve([update(1, 1), update(2, 2)]),
      });
    function Sessions() {
      useHistoryPolling(
        '1',
        onTaskEvents,
        onProjectEvent,
        onNotification,
        undefined,
        onSessionEvents,
      );
      return null;
    }

    render(<Sessions />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    // Only the project on screen.
    expect(onSessionEvents).toHaveBeenCalledWith([
      { projectId: 1, taskId: 7, operation: 'update' },
    ]);
    expect(onTaskEvents).not.toHaveBeenCalled();
    expect(onNotification).not.toHaveBeenCalled();
  });

  it('passes on every change on All projects, and still reports each for its badge', async () => {
    const change = { id: 1, objectType: 'task', objectId: 10, projectId: 1, operation: 'update' };
    mockFetch
      .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve([]) })
      .mockResolvedValue({
        ok: true,
        json: () => Promise.resolve([change, { ...change, id: 2, objectId: 20, projectId: 2 }]),
      });

    render(
      <TestComponent
        selectedProjectId="all"
        onTaskEvents={onTaskEvents}
        onProjectEvent={onProjectEvent}
        onNotification={onNotification}
      />,
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(onTaskEvents).toHaveBeenCalledWith([
      { projectId: 1, taskId: 10, operation: 'update' },
      { projectId: 2, taskId: 20, operation: 'update' },
    ]);
    expect(onNotification.mock.calls.map(([projectId]) => projectId)).toEqual([1, 2]);
  });
});
