/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import { Trash2 } from 'lucide-preact';
import { Button } from './ui/Button';
import { Input } from './ui/Input';
import { ToggleGroup } from './ui/ToggleGroup';
import { Text } from './ui/Text';
import { ROLES } from '../types';
import type { ProjectCommand, Role } from '../types';

/** The roles a command applies to: none named means all. */
const rolesOf = (c: ProjectCommand): readonly Role[] => (c.roles.length === 0 ? ROLES : c.roles);

/** The roles to store: none named means all, including any added later. */
export const storedRoles = (roles: readonly Role[]): Role[] =>
  roles.length === ROLES.length ? [] : [...roles];

export const ROLE_ITEMS = ROLES.map((role) => ({ value: role, label: role }));

interface AgentCommandEntryProps {
  command: ProjectCommand;
  disabled: boolean;
  /** Why the last change of this command failed. */
  error?: string;
  onChange: (next: ProjectCommand) => void;
  onRemove: () => void;
}

export function AgentCommandEntry({
  command: saved,
  disabled,
  error,
  onChange,
  onRemove,
}: AgentCommandEntryProps) {
  const [command, setCommand] = useState(saved.command);
  const [description, setDescription] = useState(saved.description);
  const [confirming, setConfirming] = useState(false);
  // The server trims both, so spaces around them are no edit.
  const edited = command.trim() !== saved.command || description.trim() !== saved.description;
  const roles = rolesOf(saved);
  const canSave = !disabled && edited && !!command.trim() && !!description.trim();

  const handleSave = (e: Event) => {
    e.preventDefault();
    if (!canSave) return;
    setCommand(command.trim());
    setDescription(description.trim());
    onChange({ ...saved, command: command.trim(), description: description.trim() });
  };

  return (
    <li className="command-entry">
      <form className="command-fields" onSubmit={handleSave}>
        <Input
          value={command}
          onValueChange={setCommand}
          className="command-input"
          aria-label={`Command of ${saved.command}`}
        />
        <Input
          value={description}
          onValueChange={setDescription}
          aria-label={`Description of ${saved.command}`}
        />
        <div className="command-actions">
          <Button
            type="submit"
            variant="secondary"
            className="command-action"
            aria-label={`Save ${saved.command}`}
            aria-disabled={!canSave}
          >
            Save
          </Button>
          {/* A second click confirms. */}
          <Button
            variant="ghost"
            className="btn-ghost-danger command-action"
            aria-label={
              confirming ? `Confirm removing ${saved.command}` : `Remove ${saved.command}`
            }
            aria-disabled={disabled}
            // Moving on cancels. Safari does not focus a clicked button, hence both.
            onBlur={() => setConfirming(false)}
            onMouseLeave={() => setConfirming(false)}
            onClick={() => {
              if (disabled) return;
              if (confirming) onRemove();
              else setConfirming(true);
            }}
          >
            {confirming ? 'Remove?' : <Trash2 size={14} />}
          </Button>
        </div>
      </form>
      {/* Saved at once, without the edits still in the fields above. */}
      <ToggleGroup
        type="multiple"
        items={ROLE_ITEMS}
        value={roles}
        label={saved.command}
        disabled={disabled}
        // No role would mean every role: remove the command instead.
        required
        onValueChange={(next) => onChange({ ...saved, roles: storedRoles(next as Role[]) })}
      />
      {error && (
        <div role="alert">
          <Text small className="text-type-bug">
            {error}
          </Text>
        </div>
      )}
    </li>
  );
}
