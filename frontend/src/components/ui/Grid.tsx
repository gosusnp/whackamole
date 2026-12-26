/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface GridProps {
  children: ComponentChildren;
  columns?: 2 | 3;
}

export function Grid({ children, columns = 2 }: GridProps) {
  return (
    <div className={columns === 3 ? 'layout-grid layout-grid-3' : 'layout-grid'}>{children}</div>
  );
}
