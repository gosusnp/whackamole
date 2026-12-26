/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Check, Copy } from 'lucide-preact';
import { useEffect, useId, useState } from 'preact/hooks';
import { Button } from './Button';

interface CopyableValueProps {
  value: string;
  /** Names the copy button, such as "Copy session ID". */
  label: string;
}

/** A value to copy. It can be selected in one click where there is no clipboard. */
export function CopyableValue({ value, label }: CopyableValueProps) {
  const [result, setResult] = useState<'copied' | 'failed'>();
  const valueId = useId();

  useEffect(() => {
    if (result !== 'copied') return;
    const timer = setTimeout(() => setResult(undefined), 2000);
    return () => clearTimeout(timer);
  }, [result]);

  const copy = () =>
    navigator.clipboard.writeText(value).then(
      () => setResult('copied'),
      () => setResult('failed'),
    );

  const Icon = result === 'copied' ? Check : Copy;

  return (
    <span className="copyable">
      <span id={valueId} className="copyable-value">
        {value}
      </span>
      {/* Only in a secure context: not over plain HTTP from another host name. */}
      {!!navigator.clipboard && (
        <Button variant="ghost" aria-label={label} aria-describedby={valueId} onClick={copy}>
          <Icon size={14} aria-hidden="true" />
        </Button>
      )}
      {/* Always present, so that screen readers hear it change. */}
      <span role="status" className="visually-hidden">
        {result === 'copied' ? 'Copied' : ''}
      </span>
      {result === 'failed' && (
        <span role="alert" className="text-error">
          Couldn't copy. Select the value instead.
        </span>
      )}
    </span>
  );
}
