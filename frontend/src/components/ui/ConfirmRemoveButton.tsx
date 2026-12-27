/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import { Trash2 } from 'lucide-preact';
import { Button } from './Button';

interface ConfirmRemoveButtonProps {
  /** What is removed, for the label. */
  name: string;
  disabled: boolean;
  onRemove: () => void;
}

/** Removes on a second click. */
export function ConfirmRemoveButton({ name, disabled, onRemove }: ConfirmRemoveButtonProps) {
  const [confirming, setConfirming] = useState(false);

  return (
    <Button
      variant="ghost"
      className="btn-ghost-danger entry-action"
      aria-label={confirming ? `Confirm removing ${name}` : `Remove ${name}`}
      // Not disabled, which would drop the keyboard focus during a request.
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
  );
}
