/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import * as RadixToggleGroup from '@radix-ui/react-toggle-group';

interface ToggleItem {
  value: string;
  label: string;
}

interface SingleToggleGroupProps {
  type?: 'single';
  items: ToggleItem[];
  value: string;
  onValueChange: (value: string) => void;
  /** Names the group. */
  label?: string;
  disabled?: boolean;
}

/** Equal-width chips, several of which can be on. */
interface MultipleToggleGroupProps {
  type: 'multiple';
  items: ToggleItem[];
  value: readonly string[];
  onValueChange: (value: string[]) => void;
  /** Names the group, and each item for screen readers. */
  label: string;
  disabled?: boolean;
  /** Keeps the only selected item on. */
  required?: boolean;
}

export function ToggleGroup(props: SingleToggleGroupProps | MultipleToggleGroupProps) {
  if (props.type === 'multiple') return <MultipleToggleGroup {...props} />;

  const { items, value, onValueChange, label, disabled } = props;
  return (
    <RadixToggleGroup.Root
      className="toggle-group-root"
      type="single"
      aria-label={label}
      value={value}
      onValueChange={(val) => {
        if (val && !disabled) onValueChange(val);
      }}
    >
      {items.map((item) => (
        <RadixToggleGroup.Item
          key={item.value}
          className="toggle-group-item"
          value={item.value}
          data-value={item.value}
          aria-disabled={disabled}
        >
          {item.label}
        </RadixToggleGroup.Item>
      ))}
    </RadixToggleGroup.Root>
  );
}

// Inactive items are not `disabled`, which would take the keyboard focus away.
function MultipleToggleGroup({
  items,
  value,
  onValueChange,
  label,
  disabled,
  required,
}: MultipleToggleGroupProps) {
  return (
    <RadixToggleGroup.Root
      className="chip-group"
      type="multiple"
      aria-label={label}
      value={[...value]}
      onValueChange={(next) => {
        if (disabled || (required && next.length === 0)) return;
        onValueChange(next);
      }}
    >
      {items.map((item) => {
        const kept = required && value.length === 1 && value[0] === item.value;
        return (
          <RadixToggleGroup.Item
            key={item.value}
            className="chip"
            value={item.value}
            aria-label={`${item.label}: ${label}`}
            aria-disabled={disabled || kept}
            title={kept ? 'At least one is needed' : undefined}
          >
            {item.label}
          </RadixToggleGroup.Item>
        );
      })}
    </RadixToggleGroup.Root>
  );
}
