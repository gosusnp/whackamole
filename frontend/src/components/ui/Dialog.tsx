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
        <RadixDialog.Overlay className="data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 fixed inset-0 z-50 bg-black/50 backdrop-blur-sm" />
        <RadixDialog.Content
          className={`${wide ? 'max-w-3xl' : 'max-w-lg'} border-border-base bg-bg-surface data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[state=closed]:slide-out-to-left-1/2 data-[state=closed]:slide-out-to-top-[48%] data-[state=open]:slide-in-from-left-1/2 data-[state=open]:slide-in-from-top-[48%] fixed top-[50%] left-[50%] z-50 flex max-h-[90vh] w-full translate-x-[-50%] translate-y-[-50%] flex-col gap-4 rounded-lg border p-6 shadow-lg duration-200`}
        >
          <div className="flex flex-col space-y-1.5 text-center sm:text-left">
            {title && (
              <RadixDialog.Title className="text-lg leading-none font-semibold tracking-tight">
                {title}
              </RadixDialog.Title>
            )}
          </div>
          {/* Scrolls under the title and the close button. The margin keeps focus rings whole. */}
          <div className="-m-1 min-h-0 overflow-y-auto p-1">{children}</div>
          <RadixDialog.Close className="ring-offset-background focus:ring-ring data-[state=open]:bg-accent data-[state=open]:text-muted-foreground absolute top-4 right-4 rounded-sm opacity-70 transition-opacity hover:opacity-100 focus:ring-2 focus:ring-offset-2 focus:outline-none disabled:pointer-events-none">
            <X className="h-4 w-4" />
            <span className="sr-only">Close</span>
          </RadixDialog.Close>
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}
