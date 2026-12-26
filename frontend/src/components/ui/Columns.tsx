/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface ColumnsProps {
  children: ComponentChildren;
  vertical?: boolean;
  gap?: 2 | 4 | 6 | 8;
  fullWidth?: boolean;
  className?: string;
}

const gapMap = {
  2: 'layout-gap-2',
  4: 'layout-gap-4',
  6: 'layout-gap-6',
  8: 'layout-gap-8',
} as const;

export function Columns({
  children,
  vertical = false,
  gap = 6,
  fullWidth = true,
  className: extraClassName,
}: ColumnsProps) {
  const baseClassName = vertical ? 'layout-columns layout-columns-vertical' : 'layout-columns';
  let fullClassName = `${baseClassName} ${gapMap[gap]} ${extraClassName || ''}`;
  if (fullWidth) fullClassName += ' layout-full';

  return <div className={fullClassName.trim()}>{children}</div>;
}

interface ColumnProps {
  children: ComponentChildren;
  className?: string;
  /** Keeps the children mounted, and their state with them. */
  hidden?: boolean;
}

export function Column({ children, className: extraClassName, hidden }: ColumnProps) {
  const baseClassName = 'column-flex';
  const fullClassName = extraClassName ? `${baseClassName} ${extraClassName}` : baseClassName;
  return (
    <div className={fullClassName} hidden={hidden}>
      {children}
    </div>
  );
}
