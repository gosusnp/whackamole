/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/preact';
import { AllowedDirectories } from './AllowedDirectories';

const ok = (body: unknown) => ({ ok: true, json: () => Promise.resolve(body) });
const input = () => screen.getByLabelText('New directory');

describe('AllowedDirectories', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    mockFetch.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  it('warns under a directory that other projects list', async () => {
    mockFetch.mockResolvedValueOnce(ok([]));
    mockFetch.mockResolvedValueOnce(ok({ path: '/home/me/app', warning: 'Also listed by web' }));
    render(<AllowedDirectories projectId={3} open />);

    await screen.findByText(/No directories yet/);
    fireEvent.input(input(), { target: { value: '~/app' } });
    fireEvent.submit(input().closest('form')!);

    expect(await screen.findByRole('alert')).toHaveTextContent('Also listed by web');
  });

  it('adds a directory as the server stores it, then removes it', async () => {
    mockFetch.mockResolvedValueOnce(ok([]));
    mockFetch.mockResolvedValueOnce(ok({ path: '/home/me/app' }));
    mockFetch.mockResolvedValueOnce({ ok: true });
    render(<AllowedDirectories projectId={3} open />);

    await screen.findByText(/No directories yet/);
    // A pasted leading space is dropped.
    fireEvent.input(input(), { target: { value: ' ~/app' } });
    fireEvent.submit(input().closest('form')!);

    expect(await screen.findByText('/home/me/app')).toBeInTheDocument();
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/directories',
      expect.objectContaining({ method: 'POST', body: '{"path":"~/app"}' }),
    );
    expect(screen.getByRole('status')).toHaveTextContent('Running checkers keep');

    // A second click confirms.
    fireEvent.click(screen.getByRole('button', { name: 'Remove /home/me/app' }));
    expect(mockFetch).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByRole('button', { name: 'Confirm removing /home/me/app' }));
    await waitFor(() => expect(screen.queryByText('/home/me/app')).not.toBeInTheDocument());
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/directories?path=%2Fhome%2Fme%2Fapp',
      { method: 'DELETE' },
    );
  });

  it('says in its row why a directory was not removed', async () => {
    mockFetch.mockResolvedValueOnce(ok(['/home/me/app', '/home/me/other']));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('nope') });
    render(<AllowedDirectories projectId={3} open />);

    fireEvent.click(await screen.findByRole('button', { name: 'Remove /home/me/app' }));
    fireEvent.click(screen.getByRole('button', { name: 'Confirm removing /home/me/app' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('nope');
    // In the row acted on, and the directory stays listed.
    expect(alert.closest('li')).toHaveTextContent('/home/me/app');
  });

  it('says why a directory was refused and keeps what was typed', async () => {
    mockFetch.mockResolvedValueOnce(ok([]));
    mockFetch.mockResolvedValueOnce({
      ok: false,
      text: () => Promise.resolve('no such directory'),
    });
    render(<AllowedDirectories projectId={3} open />);

    await screen.findByText(/No directories yet/);
    fireEvent.input(input(), { target: { value: '/nope' } });
    fireEvent.submit(input().closest('form')!);

    expect(await screen.findByRole('alert')).toHaveTextContent('no such directory');
    expect(input()).toHaveValue('/nope');
  });
});
