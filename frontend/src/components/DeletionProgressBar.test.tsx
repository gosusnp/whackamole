/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, act, cleanup } from '@testing-library/preact';
import { DeletionProgressBar } from './DeletionProgressBar';
import { DeletionProvider, useDeletion, DELETION_DURATION } from '../contexts/DeletionContext';

const TestWrapper = ({ startTime }: { startTime: number }) => {
  const { startDeletion } = useDeletion();

  return (
    <div>
      <button data-testid="start" onClick={() => startDeletion(1, 1)}>
        Start
      </button>
      <DeletionProgressBar taskId={1} startTime={startTime} />
    </div>
  );
};

describe('DeletionProgressBar', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true }));
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('shrinks as the time to undo runs out', async () => {
    const { getByTestId, getByRole } = render(
      <DeletionProvider>
        <TestWrapper startTime={Date.now()} />
      </DeletionProvider>,
    );

    await act(async () => {
      getByTestId('start').click();
    });
    await act(async () => {
      vi.advanceTimersByTime(DELETION_DURATION / 2);
    });

    expect(Number(getByRole('progressbar').getAttribute('aria-valuenow'))).toBeCloseTo(50, -1);
  });
});
