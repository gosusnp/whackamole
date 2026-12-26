/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/preact';
import { Markdown } from './Markdown';

describe('Markdown', () => {
  it('wraps content in prose-content class', () => {
    const { container } = render(<Markdown content="Hello world" />);
    expect(container.firstChild).toHaveClass('prose-content');
  });

  it('renders the content', () => {
    render(<Markdown content="Hello world" />);
    expect(screen.getByText('Hello world')).toBeInTheDocument();
  });

  it.each([
    ['an inline image', '![chart](https://example.com/a)', '[image not shown: chart]'],
    ['a reference image', '![chart][r]\n\n[r]: https://example.com/a', '[image not shown: chart]'],
    ['an image without alt text', '![](https://example.com/a)', '[image not shown]'],
  ])('shows a placeholder for %s', (_, content, placeholder) => {
    const { container } = render(<Markdown content={content} />);
    expect(screen.getByText(placeholder)).toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
    expect(container.innerHTML).not.toContain('example.com');
  });

  it('keeps the link around a linked image', () => {
    const { container } = render(
      <Markdown content="[![badge](https://example.com/a)](https://example.com/b)" />,
    );
    expect(screen.getByRole('link', { name: '[image not shown: badge]' })).toHaveAttribute(
      'href',
      'https://example.com/b',
    );
    expect(container.querySelector('img')).toBeNull();
  });
});
