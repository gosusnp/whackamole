/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

interface MarkdownProps {
  content: string;
}

// Agents write this text, and an image's address can carry data out, so none is loaded.
// `unknown`: Preact types `alt` as possibly a signal, though react-markdown passes a string.
function OmittedImage({ alt }: { alt?: unknown }) {
  return (
    <span className="prose-image-omitted">
      {alt ? `[image not shown: ${String(alt)}]` : '[image not shown]'}
    </span>
  );
}

export function Markdown({ content }: MarkdownProps) {
  return (
    <div className="prose-content">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={{ img: OmittedImage }}>
        {content}
      </ReactMarkdown>
    </div>
  );
}
