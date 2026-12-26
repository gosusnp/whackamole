/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface BadgeProps {
  children: ComponentChildren;
  /** As wide as its text. Otherwise all have one width, so that what follows lines up. */
  fit?: boolean;
  strong?: boolean;
}

export function Badge({ children, fit, strong }: BadgeProps) {
  const classes = ['badge', fit ? 'badge-fit' : '', strong ? 'badge-strong' : ''];
  return <span className={classes.filter(Boolean).join(' ')}>{children}</span>;
}
