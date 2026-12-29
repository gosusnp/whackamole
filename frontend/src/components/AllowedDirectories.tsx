/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useRef } from 'preact/hooks';
import { Button } from './ui/Button';
import { ConfirmRemoveButton } from './ui/ConfirmRemoveButton';
import { Input } from './ui/Input';
import { Text } from './ui/Text';
import { Heading } from './ui/Heading';
import { Columns } from './ui/Columns';

interface AllowedDirectoriesProps {
  projectId: number;
  /** Whether the dialog holding it is open: the list is read on each opening. */
  open: boolean;
}

interface DirectoryEntryProps {
  path: string;
  disabled: boolean;
  /** Why removing this directory failed. */
  error?: string;
  /** What adding this directory did not settle. */
  warning?: string;
  onRemove: () => void;
}

function DirectoryEntry({ path, disabled, error, warning, onRemove }: DirectoryEntryProps) {
  return (
    <li className="entry-card">
      <div className="directory-row">
        <span className="directory-path">{path}</span>
        <ConfirmRemoveButton name={path} disabled={disabled} onRemove={onRemove} />
      </div>
      {warning && (
        <div role="alert">
          <Text small className="text-danger">
            {warning}
          </Text>
        </div>
      )}
      {error && (
        <div role="alert">
          <Text small className="text-danger">
            {error}
          </Text>
        </div>
      )}
    </li>
  );
}

export function AllowedDirectories({ projectId, open }: AllowedDirectoriesProps) {
  const [paths, setPaths] = useState<string[] | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [path, setPath] = useState('');
  // `at` is the directory the user acted on, or null for the add form.
  const [error, setError] = useState<{ at: string | null; message: string } | null>(null);
  const [warning, setWarning] = useState<{ at: string; message: string } | null>(null);
  const [pending, setPending] = useState(false);
  const [changed, setChanged] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const url = `/api/projects/${projectId}/directories`;

  useEffect(() => {
    if (!open) return;
    let superseded = false;
    setPaths(null);
    setLoadError(false);
    setPath('');
    setError(null);
    setWarning(null);
    setChanged(false);
    fetch(url)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch directories: ${res.status}`);
        const data = (await res.json()) as string[];
        if (!superseded) setPaths(data);
      })
      .catch((err) => {
        if (superseded) return;
        console.error('Failed to fetch directories', err);
        setLoadError(true);
      });
    return () => {
      superseded = true;
    };
  }, [open, url]);

  const change = async (
    at: string | null,
    request: () => Promise<Response>,
    apply: (res: Response) => unknown,
  ) => {
    setPending(true);
    setError(null);
    setWarning(null);
    try {
      const res = await request();
      if (!res.ok) {
        setError({ at, message: (await res.text()).trim() || `Request failed: ${res.status}` });
        return;
      }
      await apply(res);
      setChanged(true);
      inputRef.current?.focus();
    } catch (err) {
      console.error('Failed to change directories', err);
      setError({ at, message: 'The request failed. Check that whack ui is running.' });
    } finally {
      setPending(false);
    }
  };

  const canAdd = !pending && path.trim();

  const handleAdd = (e: Event) => {
    e.preventDefault();
    if (!canAdd) return;
    change(
      null,
      () =>
        fetch(url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          // A leading space is a slip: a path here is absolute.
          body: JSON.stringify({ path: path.trimStart() }),
        }),
      async (res) => {
        const added = (await res.json()) as { path: string; warning?: string };
        if (added.warning) setWarning({ at: added.path, message: added.warning });
        setPaths((prev) => [...(prev ?? []), added.path]);
        setPath('');
      },
    );
  };

  const handleRemove = (removed: string) =>
    change(
      removed,
      () => fetch(`${url}?path=${encodeURIComponent(removed)}`, { method: 'DELETE' }),
      () => setPaths((prev) => (prev ?? []).filter((p) => p !== removed)),
    );

  return (
    <Columns vertical gap={2}>
      <Heading level={3} noMargin className="heading-section">
        Allowed directories
      </Heading>
      <Text small muted>
        In these directories and the directories inside them, agents and the CLI use this project,
        and its commands, auto mode, Docker socket and sandbox settings apply.
      </Text>
      {loadError ? (
        <div role="alert">
          <Text small className="text-danger">
            Failed to load directories. Close and reopen to try again.
          </Text>
        </div>
      ) : !paths ? (
        <Text small muted>
          Loading directories...
        </Text>
      ) : (
        <>
          {paths.length === 0 ? (
            <Text small>
              No directories yet, so commands, auto mode, Docker socket and sandbox settings don't
              apply.
            </Text>
          ) : (
            <ul className="entry-list">
              {paths.map((p) => (
                <DirectoryEntry
                  key={p}
                  path={p}
                  disabled={pending}
                  error={error?.at === p ? error.message : undefined}
                  warning={warning?.at === p ? warning.message : undefined}
                  onRemove={() => handleRemove(p)}
                />
              ))}
            </ul>
          )}
          <form onSubmit={handleAdd} className="directory-form">
            <Input
              value={path}
              onValueChange={setPath}
              placeholder="/path/to/repo"
              className="input-mono"
              aria-label="New directory"
              inputRef={inputRef}
            />
            <Button type="submit" className="entry-action" disabled={!canAdd}>
              Add
            </Button>
          </form>
          {/* Always present, so that screen readers hear it change. */}
          <Text small muted role="status" className={changed ? undefined : 'visually-hidden'}>
            {changed ? 'Running checkers keep their old permissions until stopped and woken.' : ''}
          </Text>
          {error && error.at === null && (
            <div role="alert">
              <Text small className="text-danger">
                {error.message}
              </Text>
            </div>
          )}
        </>
      )}
    </Columns>
  );
}
