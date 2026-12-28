/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useRef } from 'preact/hooks';
import { Dialog } from './ui/Dialog';
import { Button } from './ui/Button';
import { Input } from './ui/Input';
import { ToggleGroup } from './ui/ToggleGroup';
import { AllowedDirectories } from './AllowedDirectories';
import { CheckerModeSetting } from './CheckerModeSetting';
import { SandboxSettings } from './SandboxSettings';
import { AgentCommandEntry, storedRoles, ROLE_ITEMS } from './AgentCommandEntry';
import { Text } from './ui/Text';
import { Heading } from './ui/Heading';
import { Columns } from './ui/Columns';
import { ROLES } from '../types';
import type { ProjectCommand, Role } from '../types';

interface CrewSettingsDialogProps {
  projectId: number;
  projectName?: string;
}

export function CrewSettingsDialog({ projectId, projectName }: CrewSettingsDialogProps) {
  const [open, setOpen] = useState(false);
  const [commands, setCommands] = useState<ProjectCommand[] | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [command, setCommand] = useState('');
  const [description, setDescription] = useState('');
  const [roles, setRoles] = useState<readonly Role[]>(ROLES);
  const [pending, setPending] = useState(false);
  // `at` is the command the user acted on, or null for the add form.
  const [error, setError] = useState<{ at: string | null; message: string } | null>(null);
  const [changed, setChanged] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  // A row keeps its key through a rename, so that it is not remounted and the focus stays.
  const keys = useRef(new Map<string, number>());
  const lastKey = useRef(0);
  const keyOf = (line: string) => {
    let key = keys.current.get(line);
    if (key === undefined) keys.current.set(line, (key = ++lastKey.current));
    return key;
  };
  const url = `/api/projects/${projectId}/commands`;

  useEffect(() => {
    if (!open) return;
    // A fetch still pending when the dialog closes must not touch a later opening.
    let superseded = false;
    setCommands(null);
    setLoadError(false);
    setError(null);
    setChanged(false);
    fetch(url)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch commands: ${res.status}`);
        const data = (await res.json()) as ProjectCommand[];
        if (!superseded) setCommands(data);
      })
      .catch((err) => {
        if (superseded) return;
        console.error('Failed to fetch commands', err);
        setLoadError(true);
      });
    return () => {
      superseded = true;
    };
  }, [open, url]);

  // Runs a change and shows why it failed, if it did, where the user acted.
  const change = async (
    at: string | null,
    request: () => Promise<Response>,
    apply: (res: Response) => unknown,
  ) => {
    setPending(true);
    setError(null);
    try {
      const res = await request();
      if (!res.ok) {
        setError({ at, message: (await res.text()).trim() || `Request failed: ${res.status}` });
        return;
      }
      await apply(res);
      setChanged(true);
    } catch (err) {
      console.error('Failed to change commands', err);
      setError({ at, message: 'The request failed. Check that whack ui is running.' });
    } finally {
      setPending(false);
    }
  };

  const commandUrl = (line: string) => `${url}?command=${encodeURIComponent(line)}`;
  const focusForm = () => formRef.current?.querySelector('input')?.focus();

  const handleAdd = (e: Event) => {
    e.preventDefault();
    change(
      null,
      () =>
        fetch(url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ command, description, roles: storedRoles(roles) }),
        }),
      async (res) => {
        const added = (await res.json()) as ProjectCommand;
        setCommands((prev) => [...(prev ?? []), added]);
        setCommand('');
        setDescription('');
        setRoles(ROLES);
        focusForm();
      },
    );
  };

  const handleChange = (old: string, next: ProjectCommand) =>
    change(
      old,
      () =>
        fetch(commandUrl(old), {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            command: next.command,
            description: next.description,
            roles: next.roles,
          }),
        }),
      async (res) => {
        const updated = (await res.json()) as ProjectCommand;
        if (updated.command !== old) {
          keys.current.set(updated.command, keyOf(old));
          keys.current.delete(old);
        }
        setCommands((prev) => (prev ?? []).map((p) => (p.command === old ? updated : p)));
      },
    );

  const handleRemove = (line: string) =>
    change(
      line,
      () => fetch(commandUrl(line), { method: 'DELETE' }),
      () => {
        setCommands((prev) => (prev ?? []).filter((c) => c.command !== line));
        focusForm();
      },
    );

  const canAdd = !pending && command.trim() && description.trim();

  return (
    <Dialog
      title={projectName ? `Crew settings: ${projectName}` : 'Crew settings'}
      open={open}
      onOpenChange={setOpen}
      wide
      trigger={<Button variant="secondary">Crew settings</Button>}
    >
      <Columns vertical gap={4}>
        <AllowedDirectories projectId={projectId} open={open} />
        <CheckerModeSetting projectId={projectId} open={open} />
        <SandboxSettings projectId={projectId} open={open} />
        <Heading level={3} noMargin className="heading-section">
          Commands
        </Heading>
        <Text small muted>
          Commands apply only in the allowed directories. Choose which agents are told to use each
          one. Checkers, such as the reviewer, also run it without asking; the coder still follows
          its own permissions. Role changes save at once.
        </Text>

        {loadError ? (
          <div role="alert">
            <Text small className="text-danger">
              Failed to load commands. Close and reopen to try again.
            </Text>
          </div>
        ) : !commands ? (
          <Text muted>Loading commands...</Text>
        ) : (
          <>
            {commands.length === 0 ? (
              <Text muted>No commands yet. Add one so agents lint and test the same way.</Text>
            ) : (
              <ul className="entry-list">
                {commands.map((c) => (
                  <AgentCommandEntry
                    key={keyOf(c.command)}
                    command={c}
                    error={error?.at === c.command ? error.message : undefined}
                    disabled={pending}
                    onChange={(next) => handleChange(c.command, next)}
                    onRemove={() => handleRemove(c.command)}
                  />
                ))}
              </ul>
            )}

            {changed && (
              <Text small muted>
                Running checkers keep their old permissions until stopped and woken.
              </Text>
            )}
            <form ref={formRef} onSubmit={handleAdd} className="entry-card">
              <div className="command-fields">
                <Input
                  value={command}
                  onValueChange={setCommand}
                  placeholder="make test"
                  className="input-mono"
                  aria-label="New command"
                />
                <Input
                  value={description}
                  onValueChange={setDescription}
                  placeholder="Run the tests"
                  aria-label="New description"
                />
                <div className="command-actions">
                  <Button type="submit" className="entry-action" disabled={!canAdd}>
                    Add
                  </Button>
                </div>
              </div>
              <ToggleGroup
                type="multiple"
                items={ROLE_ITEMS}
                value={roles}
                label="new command"
                required
                onValueChange={(next) => setRoles(next as Role[])}
              />
              {error && error.at === null && (
                <div role="alert">
                  <Text small className="text-danger">
                    {error.message}
                  </Text>
                </div>
              )}
            </form>
            <Text small muted>
              Checkers run these unattended, with whatever code is in the checkout. Add none that
              changes files.
            </Text>
          </>
        )}
      </Columns>
    </Dialog>
  );
}
