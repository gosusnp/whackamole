/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';
import { Text } from './Text';

interface EmptyStateProps {
  message: string;
  /** What the user can do about it. */
  children: ComponentChildren;
}

export function EmptyState({ message, children }: EmptyStateProps) {
  return (
    <div className="empty-state">
      <Text muted className="empty-state-message">
        {message}
      </Text>
      {children}
    </div>
  );
}
