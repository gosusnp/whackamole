/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';

/**
 * What is unfolded in a task's findings. It is held above their tab, which is
 * unmounted whenever another is shown.
 */
export function useFindingsView() {
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const [showClosed, setShowClosed] = useState(false);
  return { expanded, setExpanded, showClosed, setShowClosed };
}
