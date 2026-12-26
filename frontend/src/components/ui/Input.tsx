/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { Ref } from 'preact';

interface InputProps {
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  type?: 'text' | 'number' | 'email' | 'password' | 'search';
  autoFocus?: boolean;
  className?: string;
  'aria-label'?: string;
  inputRef?: Ref<HTMLInputElement>;
}

export function Input({
  value,
  onValueChange,
  placeholder,
  type = 'text',
  autoFocus,
  className: extraClassName,
  'aria-label': ariaLabel,
  inputRef,
}: InputProps) {
  const baseClassName = 'input-base';
  const fullClassName = extraClassName ? `${baseClassName} ${extraClassName}` : baseClassName;

  return (
    <input
      ref={inputRef}
      type={type}
      className={fullClassName}
      value={value}
      onInput={(e) => onValueChange((e.target as HTMLInputElement).value)}
      placeholder={placeholder}
      autoFocus={autoFocus}
      aria-label={ariaLabel}
    />
  );
}
