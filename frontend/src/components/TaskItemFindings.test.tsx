/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/preact';
import { TaskItem } from './TaskItem';
import { DeletionProvider } from '../contexts/DeletionContext';
import type { Task } from '../types';

const task: Task = {
  id: 7,
  projectId: 1,
  name: 'Reviewed task',
  description: 'short',
  type: 'feat',
  status: 'review',
};

describe('TaskItem with findings', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: true, json: async () => [] })),
    );
    // jsdom lays nothing out: only a long description overflows.
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return this.textContent?.includes('long') ? 100 : 0;
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('measures a description that changed while the findings were shown', async () => {
    const item = (description: string) => (
      <DeletionProvider>
        <TaskItem
          task={{ ...task, description }}
          onUpdate={() => {}}
          findingSummary={{ taskId: 7, notClosed: 1, needsUser: 0 }}
        />
      </DeletionProvider>
    );
    const select = (name: RegExp) =>
      fireEvent.mouseDown(screen.getByRole('tab', { name }), { button: 0 });
    const { rerender } = render(item('short'));

    select(/Findings/);
    rerender(item('long'));
    select(/Description/);

    expect(await screen.findByRole('button', { name: 'Expand description' })).toBeTruthy();
  });
});
