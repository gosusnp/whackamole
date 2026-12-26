/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

/** A labelled value, set apart so that its text cannot pass for another field's. */
export function Field({ label, children }: { label: string; children: ComponentChildren }) {
  return (
    <div>
      <div className="field-label">{label}</div>
      <div className="field-value">{children}</div>
    </div>
  );
}
