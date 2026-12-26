/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/preact';
import { CheckerModeSetting } from './CheckerModeSetting';

const ok = (body: unknown) => ({ ok: true, json: () => Promise.resolve(body) });
const radio = (name: string) => screen.getByRole('radio', { name });

describe('CheckerModeSetting', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    mockFetch.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  it('shows the mode of the project and saves a change', async () => {
    mockFetch.mockResolvedValueOnce(ok({ checkerAutoMode: false }));
    mockFetch.mockResolvedValueOnce(ok({ checkerAutoMode: true }));
    render(<CheckerModeSetting projectId={3} open />);

    await screen.findByText(/They ask you/);
    expect(radio('Ask')).toHaveAttribute('aria-checked', 'true');
    fireEvent.click(radio('Auto'));

    await waitFor(() => expect(radio('Auto')).toHaveAttribute('aria-checked', 'true'));
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/checker-auto-mode',
      expect.objectContaining({ method: 'PUT', body: '{"enabled":true}' }),
    );
    expect(screen.getByRole('status')).toHaveTextContent('Running checkers keep');
  });

  it('keeps the old mode and says why when saving fails', async () => {
    mockFetch.mockResolvedValueOnce(ok({ checkerAutoMode: false }));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('nope') });
    render(<CheckerModeSetting projectId={3} open />);

    await screen.findByText(/They ask you/);
    fireEvent.click(radio('Auto'));

    expect(await screen.findByRole('alert')).toHaveTextContent('nope');
    expect(radio('Ask')).toHaveAttribute('aria-checked', 'true');
  });

  it('selects nothing when the mode cannot be read', async () => {
    mockFetch.mockResolvedValue({ ok: false, status: 500 });
    render(<CheckerModeSetting projectId={3} open />);

    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to load the checker mode');
    expect(screen.queryByRole('radio')).not.toBeInTheDocument();
  });
});
