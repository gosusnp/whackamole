/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface ButtonProps {
  children: ComponentChildren;
  onClick?: () => void;
  onBlur?: () => void;
  onMouseLeave?: () => void;
  variant?: 'primary' | 'secondary' | 'ghost';
  disabled?: boolean;
  /** Looks disabled but keeps the keyboard focus. onClick must check it. */
  'aria-disabled'?: boolean;
  type?: 'button' | 'submit';
  'aria-label'?: string;
  className?: string;
}

export function Button({
  children,
  onClick,
  onBlur,
  onMouseLeave,
  variant = 'primary',
  disabled,
  'aria-disabled': ariaDisabled,
  type = 'button',
  'aria-label': ariaLabel,
  className: extraClassName,
}: ButtonProps) {
  const baseClassName = `btn-base btn-${variant}`;
  const fullClassName = extraClassName ? `${baseClassName} ${extraClassName}` : baseClassName;

  return (
    <button
      type={type}
      className={fullClassName}
      onClick={onClick}
      onBlur={onBlur}
      onMouseLeave={onMouseLeave}
      disabled={disabled}
      aria-disabled={ariaDisabled}
      aria-label={ariaLabel}
    >
      {children}
    </button>
  );
}
