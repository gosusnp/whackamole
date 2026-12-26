/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

interface MarkdownProps {
  content: string;
  /** For text that must not make the browser load anything: an image's address can carry data out. */
  noImages?: boolean;
}

export function Markdown({ content, noImages }: MarkdownProps) {
  return (
    <div className="prose-content">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={noImages ? ['img'] : undefined}
      >
        {content}
      </ReactMarkdown>
    </div>
  );
}
