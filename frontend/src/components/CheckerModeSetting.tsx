/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect } from 'preact/hooks';
import { ToggleGroup } from './ui/ToggleGroup';
import { Text } from './ui/Text';
import { Heading } from './ui/Heading';
import { Columns } from './ui/Columns';

const MODES = [
  { value: 'default', label: 'Ask' },
  { value: 'auto', label: 'Auto' },
];

const EXPLANATIONS = {
  default: 'They ask you, and wait until you answer.',
  auto: 'Claude Code approves or blocks the action, so they wait for you much less. It can allow something you would have refused.',
};

interface CheckerModeSettingProps {
  projectId: number;
  /** Whether the dialog holding it is open: the mode is read on each opening. */
  open: boolean;
}

export function CheckerModeSetting({ projectId, open }: CheckerModeSettingProps) {
  // null until known, so that a project on auto is never shown as asking.
  const [auto, setAuto] = useState<boolean | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [changed, setChanged] = useState(false);
  const url = `/api/projects/${projectId}`;

  useEffect(() => {
    if (!open) return;
    let superseded = false;
    setAuto(null);
    setLoadError(false);
    setSaveError(null);
    setChanged(false);
    fetch(url)
      .then(async (res) => {
        if (!res.ok) throw new Error(`Failed to fetch the project: ${res.status}`);
        const data = (await res.json()) as { checkerAutoMode: boolean };
        if (!superseded) setAuto(data.checkerAutoMode);
      })
      .catch((err) => {
        if (superseded) return;
        console.error('Failed to fetch the checker mode', err);
        setLoadError(true);
      });
    return () => {
      superseded = true;
    };
  }, [open, url]);

  const save = async (enabled: boolean) => {
    setPending(true);
    setSaveError(null);
    try {
      const res = await fetch(`${url}/checker-auto-mode`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled }),
      });
      if (!res.ok) {
        setSaveError((await res.text()).trim() || `Request failed: ${res.status}`);
        return;
      }
      setAuto(enabled);
      setChanged(true);
    } catch (err) {
      console.error('Failed to set the checker mode', err);
      setSaveError('The request failed. Check that whack ui is running.');
    } finally {
      setPending(false);
    }
  };

  return (
    <Columns vertical gap={2}>
      <Heading level={3} noMargin className="heading-section">
        Checker permissions
      </Heading>
      {loadError ? (
        <div role="alert">
          <Text small className="text-danger">
            Failed to load the checker mode. Close and reopen to try again.
          </Text>
        </div>
      ) : auto === null ? (
        <Text small muted>
          Loading checker mode...
        </Text>
      ) : (
        <>
          <Text small muted>
            What checkers do when an action isn't already allowed.
          </Text>
          <div>
            <ToggleGroup
              items={MODES}
              value={auto ? 'auto' : 'default'}
              label="Checker mode"
              disabled={pending}
              onValueChange={(next) => save(next === 'auto')}
            />
          </div>
          <Text small muted>
            {EXPLANATIONS[auto ? 'auto' : 'default']}
          </Text>
          {/* Always present, so that screen readers hear it change. */}
          <Text small muted role="status" className={changed ? undefined : 'visually-hidden'}>
            {changed ? 'Running checkers keep their old permissions until stopped and woken.' : ''}
          </Text>
          {saveError && (
            <div role="alert">
              <Text small className="text-danger">
                {saveError}
              </Text>
            </div>
          )}
        </>
      )}
    </Columns>
  );
}
