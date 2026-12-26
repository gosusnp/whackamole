/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface TextProps {
  children: ComponentChildren;
  muted?: boolean;
  small?: boolean;
  bold?: boolean;
  className?: string;
  role?: 'alert' | 'status';
}

export function Text({ children, muted, small, bold, className: extraClassName, role }: TextProps) {
  let baseClass = 'text-body';
  if (muted) baseClass += ' text-muted';
  if (small) baseClass += ' text-small';
  if (bold) baseClass += ' text-bold';

  const fullClassName = extraClassName ? `${baseClass} ${extraClassName}` : baseClass;

  return (
    <p className={fullClassName} role={role}>
      {children}
    </p>
  );
}
