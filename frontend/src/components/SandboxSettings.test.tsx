/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/preact';
import { SandboxSettings } from './SandboxSettings';

const sandbox = {
  enabled: true,
  repoSettings: false,
  writeDirs: [],
  hosts: [],
  env: [],
  warnings: [],
  invalid: [],
};
const ok = (body: unknown) => ({ ok: true, json: () => Promise.resolve(body) });

describe('SandboxSettings', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    mockFetch.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  it('adds a host and shows the warnings that come back', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(
      ok({ ...sandbox, hosts: ['*'], warnings: ['host "*" is wide'] }),
    );
    render(<SandboxSettings projectId={3} open />);

    const input = await screen.findByLabelText('New host');
    fireEvent.input(input, { target: { value: '*' } });
    fireEvent.submit(input.closest('form')!);

    expect(await screen.findByRole('alert')).toHaveTextContent('Warning: host "*" is wide');
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox/entries',
      expect.objectContaining({ method: 'POST', body: '{"hosts":["*"]}' }),
    );
    expect(input).toHaveValue('');
    expect(input).toHaveFocus();
  });

  it('keeps what was typed and says why when saving fails', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('not a host') });
    render(<SandboxSettings projectId={3} open />);

    const input = await screen.findByLabelText('New host');
    fireEvent.input(input, { target: { value: 'a b' } });
    fireEvent.submit(input.closest('form')!);

    // Said in the list the user acted on.
    expect(await screen.findByRole('alert')).toHaveTextContent('not a host');
    expect(screen.getByRole('alert').previousElementSibling).toContainElement(input);
    expect(input).toHaveValue('a b');
  });

  it('names the entries that are not used and removes one', async () => {
    const invalid = [{ kind: 'write', name: '/c', reason: 'it now leads elsewhere' }];
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, invalid }));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('busy') });
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    render(<SandboxSettings projectId={3} open />);

    await screen.findByText('it now leads elsewhere');
    fireEvent.click(screen.getByRole('button', { name: 'Remove /c' }));
    fireEvent.click(screen.getByRole('button', { name: 'Confirm removing /c' }));

    // Said once, in the row acted on.
    expect(await screen.findByRole('alert')).toHaveTextContent('busy');

    // The button still asks to confirm.
    fireEvent.click(screen.getByRole('button', { name: 'Confirm removing /c' }));

    await waitFor(() => expect(screen.queryByText('Not used')).not.toBeInTheDocument());
    expect(screen.getByLabelText('New write directory')).toHaveFocus();
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox/entries?write=%2Fc',
      expect.objectContaining({ method: 'DELETE' }),
    );
  });

  it('turns the sandbox off', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, enabled: false }));
    render(<SandboxSettings projectId={3} open />);

    fireEvent.click(await screen.findByRole('radio', { name: 'Off' }));

    await waitFor(() => expect(screen.getByText(/unsandboxed/)).toBeInTheDocument());
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox',
      expect.objectContaining({ method: 'PUT', body: '{"enabled":false}' }),
    );
  });
});
