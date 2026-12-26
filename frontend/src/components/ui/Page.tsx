/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import type { ComponentChildren } from 'preact';

interface PageProps {
  children: ComponentChildren;
  /** No width limit, for a message in place of the page. */
  plain?: boolean;
}

export function Page({ children, plain }: PageProps) {
  return <div className={plain ? 'page-plain' : 'page'}>{children}</div>;
}
