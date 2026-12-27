/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderHook, act } from '@testing-library/preact';
import { useFindingSummaries } from './useFindingSummaries';
import { RETRY_MS } from './retry';
import type { TaskEvent } from '../types';

const failure = { ok: false, status: 500 } as Response;

describe('useFindingSummaries', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => failure),
    );
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

  it('drops the pending retry on unmount', async () => {
    const { unmount } = renderHook(() => useFindingSummaries(1));
    await wait(0);

    unmount();
    await wait(2 * RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('does not try again when a request fails after unmount', async () => {
    let answer: (res: Response) => void = () => {};
    vi.mocked(fetch).mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const { unmount } = renderHook(() => useFindingSummaries(1));
    await wait(0);

    unmount();
    answer(failure);
    await wait(2 * RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('drops the pending retry when a change fetches the counts again', async () => {
    const { rerender } = renderHook(
      ({ events }: { events?: TaskEvent[] } = {}) => useFindingSummaries(1, events),
      { initialProps: {} },
    );
    await wait(0);

    rerender({ events: [{ projectId: 1, taskId: 7, operation: 'update' }] });
    await wait(0);
    expect(fetch).toHaveBeenCalledTimes(2);
    // One retry is left, not one for each failure.
    await wait(RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(3);
  });
});
