/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Check, Circle, CircleDot } from 'lucide-preact';

export interface StepListItem {
  id: number;
  label: string;
  state: 'todo' | 'doing' | 'done';
}

// Each state has its own shape and words, so that none relies on colour.
const STATES = {
  todo: { Icon: Circle, words: 'to do' },
  doing: { Icon: CircleDot, words: 'in progress' },
  done: { Icon: Check, words: 'done' },
};

/** Steps in order, each with how far it is. Read-only. */
export function StepList({ items }: { items: StepListItem[] }) {
  return (
    <ol className="step-list">
      {items.map(({ id, label, state }) => {
        const { Icon, words } = STATES[state];
        return (
          <li key={id} className={`step step-${state}`}>
            <Icon size={14} className="step-icon" aria-hidden="true" />
            <span className="visually-hidden">{words}:</span>
            <span className="step-label">{label}</span>
          </li>
        );
      })}
    </ol>
  );
}
