/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useRef } from 'preact/hooks';
import { ToggleGroup } from './ui/ToggleGroup';
import { Text } from './ui/Text';
import { Heading } from './ui/Heading';
import { Columns } from './ui/Columns';
import { ConfirmRemoveButton } from './ui/ConfirmRemoveButton';
import { CopyableValue } from './ui/CopyableValue';
import { SandboxList } from './SandboxList';
import type { Sandbox } from '../types';

const ON_OFF = [
  { value: 'on', label: 'On' },
  { value: 'off', label: 'Off' },
];

const REPO_SETTINGS = [
  { value: 'ignore', label: 'Ignore' },
  { value: 'load', label: 'Load' },
];

const DOCTOR_COMMAND = '/whackamole:doctor';
const NO_EFFECT = 'No effect while the sandbox is off';

interface SandboxSettingsProps {
  projectId: number;
  /** Whether the dialog holding it is open: the settings are read on each opening. */
  open: boolean;
}

export function SandboxSettings({ projectId, open }: SandboxSettingsProps) {
  // null until known, so that no project is shown as sandboxed by guess.
  const [sandbox, setSandbox] = useState<Sandbox | null>(null);
  const [loadError, setLoadError] = useState(false);
  // `at` is the control the user acted on.
  const [saveError, setSaveError] = useState<{ at: string; message: string } | null>(null);
  const [pending, setPending] = useState(false);
  const [changed, setChanged] = useState(false);
  const [dockerSocketChanged, setDockerSocketChanged] = useState(false);
  const inputs = {
    read: useRef<HTMLInputElement>(null),
    write: useRef<HTMLInputElement>(null),
    host: useRef<HTMLInputElement>(null),
    env: useRef<HTMLInputElement>(null),
  };
  const url = `/api/projects/${projectId}/sandbox`;

  useEffect(() => {
    if (!open) return;
    let superseded = false;
    setSandbox(null);
    setLoadError(false);
    setSaveError(null);
    setChanged(false);
    setDockerSocketChanged(false);
    fetch(url)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch the sandbox: ${res.status}`);
        const data = (await res.json()) as Sandbox;
        if (!superseded) setSandbox(data);
      })
      .catch((err) => {
        if (superseded) return;
        console.error('Failed to fetch the sandbox', err);
        setLoadError(true);
      });
    return () => {
      superseded = true;
    };
  }, [open, url]);

  // Every change answers with the settings as they now are.
  const change = async (at: string, method: string, path: string, body?: unknown) => {
    setPending(true);
    setSaveError(null);
    try {
      const res = await fetch(path, {
        method,
        ...(body !== undefined && {
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
        }),
      });
      if (!res.ok) {
        setSaveError({ at, message: (await res.text()).trim() || `Request failed: ${res.status}` });
        return false;
      }
      setSandbox((await res.json()) as Sandbox);
      if (at === 'dockerSocket') setDockerSocketChanged(true);
      else setChanged(true);
      return true;
    } catch (err) {
      console.error('Failed to change the sandbox', err);
      setSaveError({ at, message: 'The request failed. Check that whack ui is running.' });
      return false;
    } finally {
      setPending(false);
    }
  };

  const add = (
    kind: string,
    entry: Partial<Pick<Sandbox, 'readPaths' | 'writeDirs' | 'hosts' | 'env'>>,
  ) => change(kind, 'POST', `${url}/entries`, entry);
  const remove = (kind: string, name: string, at = kind) =>
    change(at, 'DELETE', `${url}/entries?${kind}=${encodeURIComponent(name)}`);
  // An unused entry's row has errors of its own, and is gone once removed.
  const removeUnused = async (kind: keyof typeof inputs, name: string) => {
    if (await remove(kind, name, `unused ${kind} ${name}`)) inputs[kind].current?.focus();
  };
  const errorAt = (at: string) => (saveError?.at === at ? saveError.message : undefined);
  const alertAt = (at: string) =>
    errorAt(at) && (
      <div role="alert">
        <Text small className="text-danger">
          {errorAt(at)}
        </Text>
      </div>
    );

  // Why the Docker socket can never apply on this machine.
  const dockerSocketInert =
    sandbox?.dockerSocketUnsupported &&
    `Checkers get no Docker access: ${sandbox.dockerSocketUnavailable}`;

  return (
    <Columns vertical gap={2}>
      <Heading level={3} noMargin className="heading-section">
        Checker sandbox
      </Heading>
      {loadError ? (
        <div role="alert">
          <Text small className="text-danger">
            Failed to load the sandbox settings. Close and reopen to try again.
          </Text>
        </div>
      ) : !sandbox ? (
        <Text small muted>
          Loading sandbox settings...
        </Text>
      ) : (
        <>
          <Text small muted>
            The sandbox limits where the commands checkers run can write and connect. It is not a
            security boundary.
          </Text>
          <Text small muted>
            Checkers are blocked from reading common credential files, such as SSH and cloud keys,
            and <code>.env</code> files
            {sandbox.enabled && ', unless you name the blocked path itself below'}.{' '}
            <code>{'whack project sandbox show <key>'}</code> lists them.
          </Text>
          <div>
            <ToggleGroup
              items={ON_OFF}
              value={sandbox.enabled ? 'on' : 'off'}
              label="Sandbox"
              disabled={pending}
              onValueChange={(next) => change('enabled', 'PUT', url, { enabled: next === 'on' })}
            />
          </div>
          {!sandbox.enabled && (
            <Text small muted>
              In the allowed directories, checkers run project commands unsandboxed. That code can
              read credential and <code>.env</code> files, write files, reach any host and use
              Docker. The repository's settings are loaded, so its hooks run and its allow rules can
              approve commands. Edit tools are denied only in the worktrees that exist when a
              checker starts. With auto mode on, only Claude Code's classifier stands between a
              misled checker and your account.
            </Text>
          )}
          {alertAt('enabled')}
          {sandbox.enabled && sandbox.unavailable && (
            <div role="alert">
              <Text small className="text-danger">
                Checkers will not start on this machine: {sandbox.unavailable}
              </Text>
            </div>
          )}
          {/* Hidden where checkers are unsandboxed or cannot start: there is no sandbox to diagnose. */}
          {sandbox.enabled && !sandbox.unavailable && (
            <div>
              <Text small muted>
                To find what your checks need, run this in a new Claude Code session, in one of the
                project's allowed directories:
              </Text>
              <CopyableValue value={DOCTOR_COMMAND} label="Copy the doctor command" />
            </div>
          )}
          {/* One element whether on or off, so that what is typed stays. */}
          <div
            role={sandbox.enabled ? undefined : 'group'}
            aria-label={sandbox.enabled ? undefined : NO_EFFECT}
          >
            <Columns vertical gap={2}>
              {!sandbox.enabled && (
                <>
                  <Text small bold>
                    {NO_EFFECT}
                  </Text>
                  <Text small muted>
                    What is set here is kept for when it is on.
                  </Text>
                </>
              )}
              <Text small muted>
                The repository's Claude Code settings. Loading them lets the repository get around
                the sandbox.
                {!sandbox.enabled &&
                  ' Loaded now in the allowed directories, whatever is chosen here.'}
              </Text>
              <div>
                <ToggleGroup
                  items={REPO_SETTINGS}
                  value={sandbox.repoSettings ? 'load' : 'ignore'}
                  label="Repository settings"
                  disabled={pending}
                  onValueChange={(next) =>
                    change('repo', 'PUT', url, { repoSettings: next === 'load' })
                  }
                />
              </div>

              {alertAt('repo')}

              <SandboxList
                title="Read without asking"
                description="Files or directories checkers read without a prompt, with the sandbox on. It does not limit what else they can read. Naming a blocked credential path itself, such as ~/.npmrc, lifts its block. Only programs, such as tests, can read a .env file named here. The Read tool can also read files here that your own denyRead protects."
                empty="No paths."
                items={sandbox.readPaths.map((p) => ({ name: p, label: p }))}
                fields={[{ label: 'New read path', placeholder: '~/go/pkg/mod' }]}
                disabled={pending}
                inputRef={inputs.read}
                error={errorAt('read')}
                onAdd={([path]) => add('read', { readPaths: [path.trim()] })}
                onRemove={(name) => remove('read', name)}
              />
              <SandboxList
                title="Extra write directories"
                empty="No extra directories."
                items={sandbox.writeDirs.map((d) => ({ name: d, label: d }))}
                fields={[{ label: 'New write directory', placeholder: '~/.cache/checkers' }]}
                disabled={pending}
                inputRef={inputs.write}
                error={errorAt('write')}
                onAdd={([dir]) => add('write', { writeDirs: [dir.trim()] })}
                onRemove={(name) => remove('write', name)}
              />
              <SandboxList
                title="Network hosts"
                empty="No hosts added."
                items={sandbox.hosts.map((h) => ({ name: h, label: h }))}
                fields={[{ label: 'New host', placeholder: 'proxy.golang.org' }]}
                disabled={pending}
                inputRef={inputs.host}
                error={errorAt('host')}
                onAdd={([host]) => add('host', { hosts: [host.trim()] })}
                onRemove={(name) => remove('host', name)}
              />
              <SandboxList
                title="Environment variables"
                empty="No variables."
                items={sandbox.env.map((v) => ({ name: v.name, label: `${v.name}=${v.value}` }))}
                fields={[
                  { label: 'New variable name', placeholder: 'GOCACHE' },
                  { label: 'New variable value', placeholder: '/path/to/cache' },
                ]}
                disabled={pending}
                inputRef={inputs.env}
                error={errorAt('env')}
                onAdd={([name, value]) => add('env', { env: [{ name: name.trim(), value }] })}
                onRemove={(name) => remove('env', name)}
              />
              <Text small muted>
                Variables are stored as plain text, and the code checkers run can read them. Don't
                put secrets here.
              </Text>

              {sandbox.warnings.map((warning) => (
                <div key={warning} role="alert">
                  <Text small className="text-danger">
                    Warning: {warning}
                  </Text>
                </div>
              ))}
              {sandbox.invalid.length > 0 && (
                <>
                  <Heading level={4} noMargin>
                    Not used
                  </Heading>
                  <ul className="entry-list">
                    {sandbox.invalid.map((e) => (
                      <li key={`${e.kind} ${e.name}`} className="entry-card">
                        <div className="directory-row">
                          <span className="directory-path">{e.name}</span>
                          <ConfirmRemoveButton
                            name={e.name}
                            disabled={pending}
                            onRemove={() => removeUnused(e.kind, e.name)}
                          />
                        </div>
                        <Text small className="text-danger">
                          {e.reason}
                        </Text>
                        {alertAt(`unused ${e.kind} ${e.name}`)}
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {/* Always present, so that screen readers hear it change. */}
              <Text small muted role="status" className={changed ? undefined : 'visually-hidden'}>
                {changed
                  ? 'Running checkers keep their old sandbox settings until stopped and woken.'
                  : ''}
              </Text>
              <Columns vertical gap={2}>
                <Heading level={4} noMargin>
                  Docker socket
                </Heading>
                <Text small muted>
                  Lets sandboxed checkers use the Docker socket, for tests that start containers,
                  such as with testcontainers. macOS only.
                </Text>
                <div>
                  <ToggleGroup
                    items={ON_OFF}
                    value={sandbox.dockerSocket ? 'on' : 'off'}
                    label="Docker socket"
                    disabled={pending}
                    onValueChange={(next) =>
                      change('dockerSocket', 'PUT', url, { dockerSocket: next === 'on' })
                    }
                  />
                </div>
                {!sandbox.enabled ? (
                  <Text small muted>
                    In the allowed directories, checkers' commands can reach Docker whatever is
                    chosen here.
                  </Text>
                ) : !sandbox.dockerSocket ? (
                  <Text small muted>
                    Code run by checkers can then get full access to your user account and the
                    network. With auto mode on too, only Claude Code's classifier stands between a
                    misled checker and your account.
                  </Text>
                ) : dockerSocketInert ? (
                  <Text small muted>
                    {dockerSocketInert}
                  </Text>
                ) : (
                  // A missing socket may appear later, so the warning stays beside the reason.
                  <div role="alert">
                    <Text small className="text-danger">
                      Warning: code run by checkers can get full access to your user account and the
                      network. With auto mode on too, only Claude Code's classifier stands between a
                      misled checker and your account.
                    </Text>
                    {sandbox.dockerSocketUnavailable && (
                      <Text small className="text-danger">
                        Checkers get no Docker access now: {sandbox.dockerSocketUnavailable}
                      </Text>
                    )}
                  </div>
                )}
                {alertAt('dockerSocket')}
                {/* Always present, so that screen readers hear it change. */}
                <Text
                  small
                  muted
                  role="status"
                  className={dockerSocketChanged ? undefined : 'visually-hidden'}
                >
                  {dockerSocketChanged
                    ? 'Running checkers keep their old sandbox settings until stopped and woken.'
                    : ''}
                </Text>
              </Columns>
            </Columns>
          </div>
        </>
      )}
    </Columns>
  );
}
