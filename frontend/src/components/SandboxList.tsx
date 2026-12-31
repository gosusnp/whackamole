/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import type { RefObject } from 'preact';
import { Button } from './ui/Button';
import { ConfirmRemoveButton } from './ui/ConfirmRemoveButton';
import { Input } from './ui/Input';
import { Text } from './ui/Text';
import { Columns } from './ui/Columns';
import { Heading } from './ui/Heading';

export interface SandboxItem {
  /** What removing it names. */
  name: string;
  /** What is shown. */
  label: string;
}

interface SandboxListProps {
  title: string;
  description?: string;
  empty: string;
  items: SandboxItem[];
  /** One input for each value of a new entry. */
  fields: { label: string; placeholder: string }[];
  disabled: boolean;
  /** Of the first input, which takes the focus after a change. */
  inputRef: RefObject<HTMLInputElement>;
  /** Why the last change to this list failed. */
  error?: string;
  /** Resolves to whether the entry was saved. */
  onAdd: (values: string[]) => Promise<boolean>;
  /** Resolves to whether the entry was removed. */
  onRemove: (name: string) => Promise<boolean>;
}

/** One kind of what a project adds to its checkers' sandbox. */
export function SandboxList({
  title,
  description,
  empty,
  items,
  fields,
  disabled,
  inputRef,
  error,
  onAdd,
  onRemove,
}: SandboxListProps) {
  const [values, setValues] = useState<string[]>(() => fields.map(() => ''));
  const canAdd = !disabled && values[0].trim();

  const handleAdd = async (e: Event) => {
    e.preventDefault();
    if (!canAdd || !(await onAdd(values))) return;
    setValues(fields.map(() => ''));
    // The button that had the focus is now disabled.
    inputRef.current?.focus();
  };

  // The row that had the focus is gone.
  const handleRemove = async (name: string) => {
    if (await onRemove(name)) inputRef.current?.focus();
  };

  return (
    <Columns vertical gap={2}>
      <Heading level={4} noMargin>
        {title}
      </Heading>
      {description && (
        <Text small muted>
          {description}
        </Text>
      )}
      {items.length === 0 ? (
        <Text small>{empty}</Text>
      ) : (
        <ul className="entry-list">
          {items.map((item) => (
            <li key={item.name} className="entry-card">
              <div className="directory-row">
                <span className="directory-path">{item.label}</span>
                <ConfirmRemoveButton
                  name={item.name}
                  disabled={disabled}
                  onRemove={() => handleRemove(item.name)}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={handleAdd} className="directory-form">
        {fields.map((field, i) => (
          <Input
            key={field.label}
            value={values[i]}
            onValueChange={(next) => setValues((prev) => prev.map((v, j) => (j === i ? next : v)))}
            placeholder={field.placeholder}
            className="input-mono"
            aria-label={field.label}
            inputRef={i === 0 ? inputRef : undefined}
          />
        ))}
        <Button type="submit" className="entry-action" disabled={!canAdd}>
          Add
        </Button>
      </form>
      {error && (
        <div role="alert">
          <Text small className="text-danger">
            {error}
          </Text>
        </div>
      )}
    </Columns>
  );
}
