/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Check, Circle, CircleAlert, CircleDot, MessageSquare } from 'lucide-preact';

export interface StepListItem {
  id: string;
  label: string;
  /** 'attention' is finished with something left open; a 'note' has no progress. */
  state: 'todo' | 'doing' | 'done' | 'attention' | 'note';
}

// Each state has its own shape and words, so that none relies on colour.
const STATES = {
  todo: { Icon: Circle, words: 'to do' },
  doing: { Icon: CircleDot, words: 'in progress' },
  done: { Icon: Check, words: 'done' },
  attention: { Icon: CircleAlert, words: 'needs attention' },
  note: { Icon: MessageSquare, words: 'note' },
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
