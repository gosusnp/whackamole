/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface RowProps {
  children: ComponentChildren;
  justify?: 'start' | 'center' | 'end' | 'between';
  items?: 'start' | 'center' | 'end' | 'baseline';
  gap?: 2 | 4 | 6 | 8;
  fullWidth?: boolean;
  className?: string;
}

const justifyMap = {
  start: 'layout-justify-start',
  center: 'layout-justify-center',
  end: 'layout-justify-end',
  between: 'layout-justify-between',
} as const;
const itemsMap = {
  start: 'layout-items-start',
  center: 'layout-items-center',
  end: 'layout-items-end',
  baseline: 'layout-items-baseline',
} as const;
const gapMap = {
  2: 'layout-gap-2',
  4: 'layout-gap-4',
  6: 'layout-gap-6',
  8: 'layout-gap-8',
} as const;

export function Row({
  children,
  justify = 'start',
  items = 'center',
  gap = 4,
  fullWidth = true,
  className: extraClassName,
}: RowProps) {
  const baseClassName = `layout-row ${justifyMap[justify]} ${itemsMap[items]} ${gapMap[gap]}`;
  let fullClassName = extraClassName ? `${baseClassName} ${extraClassName}` : baseClassName;
  if (fullWidth) fullClassName += ' layout-full';

  return <div className={fullClassName}>{children}</div>;
}
