/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent, within } from '@testing-library/preact';
import { SandboxSettings } from './SandboxSettings';

const sandbox = {
  enabled: true,
  repoSettings: false,
  dockerSocket: false,
  readPaths: [],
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

  it('adds a read path', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, readPaths: ['/go/mod'] }));
    render(<SandboxSettings projectId={3} open />);

    const input = await screen.findByLabelText('New read path');
    fireEvent.input(input, { target: { value: '/go/mod' } });
    fireEvent.submit(input.closest('form')!);

    expect(await screen.findByText('/go/mod')).toBeInTheDocument();
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox/entries',
      expect.objectContaining({ method: 'POST', body: '{"readPaths":["/go/mod"]}' }),
    );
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

  it('shows the doctor command', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    render(<SandboxSettings projectId={3} open />);

    expect(await screen.findByText('/whackamole:doctor')).toBeInTheDocument();
  });

  it.each([{ enabled: false }, { unavailable: 'bubblewrap is missing' }])(
    'hides the doctor command when it cannot help: %o',
    async (state) => {
      mockFetch.mockResolvedValueOnce(ok({ ...sandbox, ...state }));
      render(<SandboxSettings projectId={3} open />);

      await screen.findByRole('group', { name: 'Sandbox' });
      expect(screen.queryByText('/whackamole:doctor')).not.toBeInTheDocument();
    },
  );

  it('turns the sandbox off', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, enabled: false }));
    render(<SandboxSettings projectId={3} open />);

    const group = await screen.findByRole('group', { name: 'Sandbox' });
    fireEvent.click(within(group).getByRole('radio', { name: 'Off' }));

    await waitFor(() => expect(screen.getByText(/unsandboxed/)).toBeInTheDocument());
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox',
      expect.objectContaining({ method: 'PUT', body: '{"enabled":false}' }),
    );
  });

  it('groups what has no effect while the sandbox is off', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, enabled: false }));
    render(<SandboxSettings projectId={3} open />);
    const name = 'No effect while the sandbox is off';

    const input = await screen.findByLabelText('New host');
    fireEvent.input(input, { target: { value: 'half' } });
    expect(screen.queryByRole('group', { name })).toBeNull();

    const toggle = screen.getByRole('group', { name: 'Sandbox' });
    fireEvent.click(within(toggle).getByRole('radio', { name: 'Off' }));

    const inactive = await screen.findByRole('group', { name });
    // What was typed is kept.
    expect(within(inactive).getByLabelText('New host')).toBe(input);
    expect(input).toHaveValue('half');
    expect(
      within(inactive).getByRole('group', { name: 'Repository settings' }),
    ).toBeInTheDocument();
    expect(within(inactive).getByRole('group', { name: 'Docker socket' })).toBeInTheDocument();
    expect(
      within(inactive).getByText(/allowed directories, .*can reach Docker whatever/),
    ).toBeInTheDocument();
  });

  it('turns the Docker socket on, and warns of what it opens', async () => {
    mockFetch.mockResolvedValueOnce(ok(sandbox));
    mockFetch.mockResolvedValueOnce(ok({ ...sandbox, dockerSocket: true }));
    render(<SandboxSettings projectId={3} open />);

    // The risk is shown before it is taken.
    await screen.findByText(/can then get full access/);
    const group = screen.getByRole('group', { name: 'Docker socket' });
    fireEvent.click(within(group).getByText('On'));

    expect(await screen.findByRole('alert')).toHaveTextContent('Warning: code run by checkers');
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/sandbox',
      expect.objectContaining({ method: 'PUT', body: '{"dockerSocket":true}' }),
    );
  });

  it('keeps the warning while Docker is unavailable', async () => {
    const dockerSocketUnavailable = 'no Docker socket';
    mockFetch.mockResolvedValueOnce(
      ok({ ...sandbox, dockerSocket: true, dockerSocketUnavailable }),
    );
    render(<SandboxSettings projectId={3} open />);

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('full access to your user account');
    expect(alert).toHaveTextContent('no Docker access now: no Docker socket');
  });

  it('says why the Docker socket can never apply', async () => {
    mockFetch.mockResolvedValueOnce(
      ok({
        ...sandbox,
        dockerSocket: true,
        dockerSocketUnavailable: 'the Docker socket option works on macOS only',
        dockerSocketUnsupported: true,
      }),
    );
    render(<SandboxSettings projectId={3} open />);

    expect(await screen.findByText(/works on macOS only$/)).toHaveTextContent(
      'Checkers get no Docker access',
    );
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
