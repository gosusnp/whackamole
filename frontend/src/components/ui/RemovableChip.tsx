/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { X } from 'lucide-preact';

interface RemovableChipProps {
  label: string;
  /** Picks the colour, for a task status or type. */
  value: string;
  /** Gets the chip, so that the focus can be moved off it. */
  onRemove: (chip: HTMLElement) => void;
}

export function RemovableChip({ label, value, onRemove }: RemovableChipProps) {
  return (
    <button
      type="button"
      className="removable-chip"
      data-value={value}
      aria-label={`Remove filter: ${label}`}
      onClick={(e) => onRemove(e.currentTarget)}
    >
      {label}
      <X size={12} />
    </button>
  );
}
