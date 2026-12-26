/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import * as RadixDialog from '@radix-ui/react-dialog';
import type { ComponentChildren } from 'preact';
import { X } from 'lucide-preact';

interface DialogProps {
  children: ComponentChildren;
  trigger?: ComponentChildren;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  title?: string;
  /** Room for rows of fields side by side. */
  wide?: boolean;
}

export function Dialog({ children, trigger, open, onOpenChange, title, wide }: DialogProps) {
  return (
    <RadixDialog.Root open={open} onOpenChange={onOpenChange}>
      {trigger && <RadixDialog.Trigger asChild>{trigger}</RadixDialog.Trigger>}
      <RadixDialog.Portal>
        <RadixDialog.Overlay className="dialog-overlay" />
        <RadixDialog.Content
          className={wide ? 'dialog-content dialog-content-wide' : 'dialog-content'}
        >
          <div className="dialog-header">
            {title && <RadixDialog.Title className="dialog-title">{title}</RadixDialog.Title>}
          </div>
          <div className="dialog-body">{children}</div>
          <RadixDialog.Close className="dialog-close">
            <X className="dialog-close-icon" />
            <span className="visually-hidden">Close</span>
          </RadixDialog.Close>
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}
