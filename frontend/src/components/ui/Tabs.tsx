/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import * as RadixTabs from '@radix-ui/react-tabs';
import type { ComponentChildren } from 'preact';

interface TabItem {
  id: string;
  label: string;
  content: ComponentChildren;
  extra?: ComponentChildren;
  notificationCount?: number;
}

interface TabsProps {
  items: TabItem[];
  defaultValue?: string;
  value?: string;
  onValueChange?: (value: string) => void;
  headerExtra?: ComponentChildren;
  /** Names the tab list, where a page has several. */
  label?: string;
  /** For tabs within a card. */
  compact?: boolean;
}

export function Tabs({
  items,
  defaultValue,
  value,
  onValueChange,
  headerExtra,
  label,
  compact,
}: TabsProps) {
  const defaultTab = defaultValue || items[0]?.id;

  return (
    <RadixTabs.Root
      className={compact ? 'tabs-root tabs-compact' : 'tabs-root'}
      defaultValue={defaultTab}
      value={value}
      onValueChange={onValueChange}
    >
      <RadixTabs.List className="tabs-list" aria-label={label}>
        {items.map((item) => (
          <RadixTabs.Trigger key={item.id} value={item.id} className="tabs-trigger">
            {item.label}
            {item.notificationCount !== undefined && item.notificationCount > 0 && (
              <span className="tabs-badge">{item.notificationCount}</span>
            )}
            {item.extra}
          </RadixTabs.Trigger>
        ))}
        {headerExtra}
      </RadixTabs.List>
      {items.map((item) => (
        <RadixTabs.Content key={item.id} value={item.id} className="tabs-content">
          {item.content}
        </RadixTabs.Content>
      ))}
    </RadixTabs.Root>
  );
}
