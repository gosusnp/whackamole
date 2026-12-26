/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, act, screen, cleanup } from '@testing-library/preact';
import { DeletionProvider, useDeletion, DELETION_DURATION } from './DeletionContext';
import { useState } from 'preact/hooks';

const TestComponent = ({ taskId }: { taskId: number }) => {
  const { startDeletion, cancelDeletion, getDeletion } = useDeletion();
  const info = getDeletion(taskId);

  return (
    <div>
      <div data-testid="status">{info ? 'deleting' : 'idle'}</div>
      <button data-testid="start" onClick={() => startDeletion(taskId, 1)}>
        Start
      </button>
      <button data-testid="cancel" onClick={() => cancelDeletion(taskId)}>
        Cancel
      </button>
    </div>
  );
};

const Sender = () => {
  const { startDeletion, cancelDeletion, commitProject, getDeletion, getFailure, deletedIds } =
    useDeletion();

  return (
    <div>
      <div data-testid="state">
        {getDeletion(1)?.sent ? 'sent' : getDeletion(1) ? 'pending' : 'idle'}
        {getFailure(1) !== undefined && ` failed:${getFailure(1)}`}
        {deletedIds.has(1) && ' deleted'}
      </div>
      <button onClick={() => startDeletion(1, 5)}>Start</button>
      <button onClick={() => cancelDeletion(1)}>Cancel</button>
      <button onClick={() => commitProject(5)}>Leave</button>
      <button onClick={() => commitProject(6)}>Leave other</button>
    </div>
  );
};

describe('DeletionContext', () => {
  const fetchMock = vi.fn();
  const click = (name: string) =>
    act(async () => {
      screen.getByText(name, { selector: 'button' }).click();
    });
  const state = () => screen.getByTestId('state').textContent;
  const renderSender = () =>
    render(
      <DeletionProvider>
        <Sender />
      </DeletionProvider>,
    );
  const request = ['/api/tasks/1', { method: 'DELETE', keepalive: true }];

  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal('fetch', fetchMock.mockReset().mockResolvedValue({ ok: true }));
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('deletes when the time to undo is over, with nothing on screen to drive it', async () => {
    renderSender();
    await click('Start');

    await act(async () => {
      await vi.advanceTimersByTimeAsync(DELETION_DURATION);
    });

    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(...request);
    expect(state()).toBe('idle deleted');
  });

  it('sends nothing once cancelled', async () => {
    renderSender();
    await click('Start');
    await click('Cancel');

    await act(async () => {
      await vi.advanceTimersByTimeAsync(DELETION_DURATION);
    });
    window.dispatchEvent(new Event('pagehide'));

    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('deletes at once when the project is left, and only that project', async () => {
    renderSender();
    await click('Start');

    await click('Leave other');
    expect(fetchMock).not.toHaveBeenCalled();

    await click('Leave');
    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(...request);
  });

  it('deletes at once when the page is left', async () => {
    renderSender();
    await click('Start');

    await act(async () => {
      window.dispatchEvent(new Event('pagehide'));
    });

    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(...request);
  });

  it('cannot be undone while the request is on its way', async () => {
    fetchMock.mockReturnValue(new Promise(() => {}));
    renderSender();
    await click('Start');
    await click('Leave');

    await click('Cancel');

    expect(state()).toBe('sent');
  });

  it('reports a request that never got through, with no reason', async () => {
    fetchMock.mockRejectedValue(new Error('offline'));
    renderSender();
    await click('Start');
    await click('Leave');

    expect(state()).toBe('idle failed:');
  });

  it('reports a refused deletion until the next try', async () => {
    fetchMock.mockResolvedValue({ ok: false, text: () => Promise.resolve('in use\n') });
    renderSender();
    await click('Start');
    await click('Leave');
    // Reading the reason takes another turn.
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(state()).toBe('idle failed:in use');

    // Trying again clears the report.
    await click('Start');
    expect(state()).toBe('pending');
  });

  it('manages pending deletions', async () => {
    const { getByTestId } = render(
      <DeletionProvider>
        <TestComponent taskId={1} />
      </DeletionProvider>,
    );

    expect(getByTestId('status').textContent).toBe('idle');

    await act(async () => {
      getByTestId('start').click();
    });

    expect(getByTestId('status').textContent).toBe('deleting');

    await act(async () => {
      getByTestId('cancel').click();
    });

    expect(getByTestId('status').textContent).toBe('idle');
  });

  it('persists state across unmount and remount', async () => {
    const Container = () => {
      const [show, setShow] = useState(true);
      return (
        <DeletionProvider>
          {show && <TestComponent taskId={1} />}
          <button data-testid="toggle" onClick={() => setShow(!show)}>
            Toggle
          </button>
        </DeletionProvider>
      );
    };

    const { getByTestId } = render(<Container />);

    // 1. Start deletion
    await act(async () => {
      getByTestId('start').click();
    });
    expect(getByTestId('status').textContent).toBe('deleting');

    // 2. Unmount child
    await act(async () => {
      getByTestId('toggle').click();
    });
    expect(screen.queryByTestId('status')).toBeNull();

    // 3. Remount child
    await act(async () => {
      getByTestId('toggle').click();
    });

    // 4. Verify state is still there
    expect(getByTestId('status').textContent).toBe('deleting');
  });
});
