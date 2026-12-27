/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderHook, act } from '@testing-library/preact';
import { useTaskFindings } from './useTaskFindings';
import { RETRY_MS } from './retry';

describe('useTaskFindings', () => {
  let fail: boolean;

  beforeEach(() => {
    fail = true;
    vi.useFakeTimers();
    vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: !fail, status: fail ? 500 : 200, json: async () => [] })),
    );
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

  it('stays failed through retries until one succeeds', async () => {
    const { result } = renderHook(() => useTaskFindings(7, 0, true));
    await wait(0);
    expect(result.current.failed).toBe(true);

    // A retry that fails too leaves the failure shown.
    await wait(RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(result.current.failed).toBe(true);

    fail = false;
    await wait(RETRY_MS);
    expect(result.current).toEqual({ findings: [], failed: false });

    // Nothing more to try.
    await wait(RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(3);
  });

  it('stops trying while the findings are not shown', async () => {
    const { rerender } = renderHook(({ shown } = { shown: true }) => useTaskFindings(7, 0, shown), {
      initialProps: { shown: true },
    });
    await wait(0);

    rerender({ shown: false });
    await wait(2 * RETRY_MS);
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
