/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/preact';
import { CrewSettingsDialog } from './CrewSettingsDialog';
import type { ComponentChildren } from 'preact';

// Radix Dialog does not run in Vitest/Preact: the content is always shown, and
// the trigger opens it.
vi.mock('@radix-ui/react-dialog', () => {
  const Pass = ({ children }: { children?: ComponentChildren }) => <div>{children}</div>;
  let open: ((next: boolean) => void) | undefined;
  return {
    Root: ({
      children,
      onOpenChange,
    }: {
      children: ComponentChildren;
      onOpenChange?: (next: boolean) => void;
    }) => {
      open = onOpenChange;
      return <div>{children}</div>;
    },
    Trigger: ({ children }: { children: ComponentChildren }) => (
      <div onClick={() => open?.(true)}>{children}</div>
    ),
    Portal: Pass,
    Overlay: Pass,
    Content: Pass,
    Title: Pass,
    Close: Pass,
  };
});

// Tested on their own; here they would take some of the mocked responses.
vi.mock('./AllowedDirectories', () => ({
  AllowedDirectories: ({ projectId }: { projectId: number }) => (
    <div>Directories of {projectId}</div>
  ),
}));
vi.mock('./CheckerModeSetting', () => ({
  CheckerModeSetting: ({ projectId }: { projectId: number }) => (
    <div>Checker mode of {projectId}</div>
  ),
}));

vi.mock('./SandboxSettings', () => ({
  SandboxSettings: ({ projectId }: { projectId: number }) => <div>Sandbox of {projectId}</div>,
}));

const ok = (body: unknown) => ({ ok: true, json: () => Promise.resolve(body) });
const existing = { command: 'make lint', description: 'Lint', roles: [] };

describe('CrewSettingsDialog', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', mockFetch);
    mockFetch.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  const open = () => {
    render(<CrewSettingsDialog projectId={3} projectName="App" />);
    fireEvent.click(screen.getByRole('button', { name: 'Crew settings' }));
  };

  const fill = (command: string, description: string) => {
    fireEvent.input(screen.getByLabelText('New command'), { target: { value: command } });
    fireEvent.input(screen.getByLabelText('New description'), { target: { value: description } });
  };

  it('shows the checker mode of the project', () => {
    mockFetch.mockResolvedValue(ok([]));
    open();

    expect(screen.getByText('Checker mode of 3')).toBeInTheDocument();
    expect(screen.getByText('Directories of 3')).toBeInTheDocument();
    expect(screen.getByText('Sandbox of 3')).toBeInTheDocument();
  });

  it('lists the commands of the project', async () => {
    mockFetch.mockResolvedValue(ok([existing]));
    open();

    expect(await screen.findByDisplayValue('make lint')).toBeInTheDocument();
    expect(mockFetch).toHaveBeenCalledWith('/api/projects/3/commands');
  });

  it('adds a command for all roles', async () => {
    mockFetch.mockResolvedValueOnce(ok([]));
    mockFetch.mockResolvedValueOnce(ok({ command: 'make test', description: 'Tests', roles: [] }));
    open();
    await screen.findByText(/No commands yet/);

    fill('make test', 'Tests');
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));

    expect(await screen.findByDisplayValue('make test')).toBeInTheDocument();
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/commands',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ command: 'make test', description: 'Tests', roles: [] }),
      }),
    );
    expect(screen.getByLabelText('New command')).toHaveValue('');
  });

  it('keeps the input and shows why adding failed', async () => {
    mockFetch.mockResolvedValueOnce(ok([]));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('invalid command') });
    open();
    await screen.findByText(/No commands yet/);

    fill('a && b', 'x');
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid command');
    expect(screen.getByLabelText('New command')).toHaveValue('a && b');
  });

  const put = (body: object) =>
    expect.objectContaining({ method: 'PUT', body: JSON.stringify(body) });

  it('toggles a role of a command', async () => {
    mockFetch.mockResolvedValueOnce(ok([existing]));
    mockFetch.mockResolvedValueOnce(ok({ ...existing, roles: ['reviewer'] }));
    open();

    fireEvent.click(await screen.findByRole('button', { name: 'coder: make lint' }));

    // The last role cannot be turned off.
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'reviewer: make lint' })).toHaveAttribute(
        'aria-disabled',
        'true',
      ),
    );
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/commands?command=make%20lint',
      put({
        command: 'make lint',
        description: 'Lint',
        roles: ['reviewer', 'ux', 'security', 'architect', 'prompt'],
      }),
    );
  });

  it('saves an edited command and description', async () => {
    const edited = { command: 'make vet', description: 'Vet', roles: [] };
    mockFetch.mockResolvedValueOnce(ok([existing]));
    mockFetch.mockResolvedValueOnce(ok(edited));
    open();

    const save = await screen.findByRole('button', { name: 'Save make lint' });
    expect(save).toHaveAttribute('aria-disabled', 'true');
    fireEvent.input(screen.getByLabelText('Command of make lint'), {
      target: { value: 'make vet' },
    });
    fireEvent.input(screen.getByLabelText('Description of make lint'), {
      target: { value: 'Vet' },
    });
    fireEvent.click(save);

    expect(await screen.findByRole('button', { name: 'Save make vet' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/projects/3/commands?command=make%20lint',
      put(edited),
    );
  });

  it('keeps the focus on a renamed command', async () => {
    mockFetch.mockResolvedValueOnce(ok([existing]));
    mockFetch.mockResolvedValueOnce(ok({ ...existing, command: 'make vet' }));
    open();

    const input = await screen.findByLabelText('Command of make lint');
    fireEvent.input(input, { target: { value: 'make vet' } });
    const save = screen.getByRole('button', { name: 'Save make lint' });
    save.focus();
    fireEvent.click(save);

    const renamed = await screen.findByRole('button', { name: 'Save make vet' });
    expect(renamed).toBe(save);
    expect(renamed).toHaveFocus();
  });

  it('shows why a change failed on its command', async () => {
    const other = { command: 'make test', description: 'Tests', roles: [] };
    mockFetch.mockResolvedValueOnce(ok([existing, other]));
    mockFetch.mockResolvedValueOnce({ ok: false, text: () => Promise.resolve('no luck') });
    open();

    fireEvent.click(await screen.findByRole('button', { name: 'coder: make lint' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('no luck');
    expect(alert.closest('li')).toContainElement(screen.getByDisplayValue('make lint'));
  });

  it('sends nothing when the last role of a command is clicked', async () => {
    mockFetch.mockResolvedValue(ok([{ ...existing, roles: ['reviewer'] }]));
    open();

    fireEvent.click(await screen.findByRole('button', { name: 'reviewer: make lint' }));

    expect(mockFetch).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'reviewer: make lint' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  });

  it('sends nothing when a role is clicked while a save is pending', async () => {
    mockFetch.mockResolvedValueOnce(ok([existing]));
    mockFetch.mockReturnValue(new Promise(() => {}));
    open();

    fireEvent.click(await screen.findByRole('button', { name: 'coder: make lint' }));
    const other = screen.getByRole('button', { name: 'ux: make lint' });
    await waitFor(() => expect(other).toHaveAttribute('aria-disabled', 'true'));
    fireEvent.click(other);

    // The load and the first save.
    expect(mockFetch).toHaveBeenCalledTimes(2);
  });

  it('does not count surrounding spaces as an edit', async () => {
    mockFetch.mockResolvedValue(ok([existing]));
    open();

    const description = await screen.findByLabelText('Description of make lint');
    fireEvent.input(description, { target: { value: 'Lint ' } });

    expect(screen.getByRole('button', { name: 'Save make lint' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
  });

  it('removes a command', async () => {
    mockFetch.mockResolvedValueOnce(ok([existing]));
    mockFetch.mockResolvedValueOnce({ ok: true });
    open();

    fireEvent.click(await screen.findByRole('button', { name: 'Remove make lint' }));
    expect(mockFetch).toHaveBeenCalledTimes(1);
    fireEvent.click(await screen.findByRole('button', { name: 'Confirm removing make lint' }));

    await waitFor(() => expect(screen.queryByDisplayValue('make lint')).not.toBeInTheDocument());
    expect(mockFetch).toHaveBeenLastCalledWith('/api/projects/3/commands?command=make%20lint', {
      method: 'DELETE',
    });
  });

  it('hides the form when loading fails', async () => {
    mockFetch.mockResolvedValue({ ok: false, status: 500 });
    open();

    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to load commands.');
    expect(screen.queryByLabelText('New command')).not.toBeInTheDocument();
  });
});
