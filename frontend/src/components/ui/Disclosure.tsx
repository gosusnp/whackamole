/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { ChevronDown, ChevronRight } from 'lucide-preact';
import type { ComponentChildren } from 'preact';

interface DisclosureProps {
  open: boolean;
  onToggle: () => void;
  /** Shown on the line that opens it. It cannot hold controls. */
  summary: ComponentChildren;
  children: ComponentChildren;
  className?: string;
}

export function Disclosure({ open, onToggle, summary, children, className }: DisclosureProps) {
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <div className={className ? `disclosure ${className}` : 'disclosure'}>
      <button type="button" className="disclosure-trigger" aria-expanded={open} onClick={onToggle}>
        <Chevron size={14} aria-hidden="true" className="disclosure-chevron" />
        <span className="disclosure-summary">{summary}</span>
      </button>
      {open && <div className="disclosure-content">{children}</div>}
    </div>
  );
}
