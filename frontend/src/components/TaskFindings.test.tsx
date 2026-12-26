/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { describe, it, expect } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/preact';
import { TaskFindings } from './TaskFindings';
import { useFindingsView } from '../hooks/useFindingsView';
import type { Finding } from '../types';

const finding = (id: string, more: Partial<Finding> = {}): Finding => ({
  id,
  kind: 'nit',
  owner: 'reviewer',
  assignee: 'coder',
  fromUser: false,
  where: '',
  what: `what of ${id}`,
  state: 'open',
  ...more,
});

const open = (id: string) => fireEvent.click(screen.getByRole('button', { name: new RegExp(id) }));

function Findings(props: { findings?: Finding[]; failed: boolean }) {
  return <TaskFindings {...props} view={useFindingsView()} />;
}

describe('TaskFindings', () => {
  it('says when it is loading and when loading failed', () => {
    const { rerender } = render(<Findings failed={false} />);
    expect(screen.getByText('Loading findings...')).toBeTruthy();

    rerender(<Findings failed />);
    expect(screen.getByText("Couldn't load findings.")).toBeTruthy();
  });

  it('loads no images from agent-written text', () => {
    const image = '![x](https://example.com/leak?d=1)';
    const { container } = render(
      <Findings
        failed={false}
        findings={[
          finding('N1', {
            what: `${image}\n\n![y][ref]\n\n<img src="https://example.com/raw">\n\n[ref]: https://example.com/ref`,
            where: image,
            ownerNote: image,
            assigneeNote: image,
            userQuestion: image,
            userAnswer: image,
          }),
        ]}
      />,
    );
    open('N1');

    expect(screen.getByText('Owner note')).toBeTruthy();
    expect(container.querySelector('img')).toBeNull();
  });

  it('says where a waiting question is answered', () => {
    render(<Findings failed={false} findings={[finding('Q1', { userQuestion: 'Which way?' })]} />);
    expect(screen.getByRole('button', { name: /waiting on you/ })).toBeTruthy();
    expect(screen.queryByText('open')).toBeNull();
    open('Q1');

    expect(screen.getByText('Which way?')).toBeTruthy();
    expect(screen.getByText(/Answer in your agent session/)).toBeTruthy();
  });

  it('sums a finding up in one line: who raised it and where it stands', () => {
    const fixed = finding('N1', { owner: 'security', state: 'closed', resolution: 'fixed' });
    const mine = finding('S1', { kind: 'suggestion', fromUser: true });
    render(<Findings failed={false} findings={[mine, fixed]} />);
    fireEvent.click(screen.getByText('Show 1 closed'));

    const row = screen.getByRole('button', { name: /N1/ });
    expect(screen.getByText('security')).toBeTruthy();
    expect(screen.getByText('fixed')).toBeTruthy();
    expect(screen.queryByText(/closed \(/)).toBeNull();
    expect(row.parentElement?.classList.contains('finding-nit')).toBe(true);
    expect(screen.getByText('you')).toBeTruthy();
  });

  it('folds closed findings away', () => {
    const closed = finding('N2', { state: 'closed', resolution: 'fixed' });
    render(<Findings failed={false} findings={[finding('N1'), closed]} />);
    expect(screen.queryByText('N2')).toBeNull();

    fireEvent.click(screen.getByText('Show 1 closed'));
    expect(screen.getByText('N2')).toBeTruthy();

    fireEvent.click(screen.getByText('Hide closed'));
    expect(screen.queryByText('N2')).toBeNull();
  });

  it('keeps a finding on screen when it is closed while being read', () => {
    const { rerender } = render(<Findings failed={false} findings={[finding('N1')]} />);
    open('N1');

    // A poll brings it back closed.
    const closed = finding('N1', { state: 'closed', resolution: 'fixed' });
    rerender(<Findings failed={false} findings={[closed]} />);
    expect(screen.getByText('What')).toBeTruthy();

    // Folding the finding itself leaves its line there.
    open('N1');
    expect(screen.getByText('N1')).toBeTruthy();
  });

  it('keeps what it shows, and says so, when a refresh fails', () => {
    render(<Findings failed findings={[finding('N1')]} />);

    expect(screen.getByText("Couldn't refresh findings.")).toBeTruthy();
    expect(screen.getByText('N1')).toBeTruthy();
  });

  it('keeps the focus on a finding closed by a poll', () => {
    const { rerender } = render(<Findings failed={false} findings={[finding('N1')]} />);
    open('N1');
    const row = screen.getByRole('button', { name: /N1/ });
    row.focus();

    const closed = finding('N1', { state: 'closed', resolution: 'fixed' });
    rerender(<Findings failed={false} findings={[closed]} />);

    expect(document.activeElement).toBe(row);
  });
});
