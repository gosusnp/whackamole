/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Disclosure } from './ui/Disclosure';
import { Button } from './ui/Button';
import { Badge } from './ui/Badge';
import { Field } from './ui/Field';
import { Markdown } from './ui/Markdown';
import { Text } from './ui/Text';
import type { useFindingsView } from '../hooks/useFindingsView';
import type { Finding } from '../types';

interface TaskFindingsProps {
  /** Unset until first loaded. In the order to show them. */
  findings?: Finding[];
  failed: boolean;
  view: ReturnType<typeof useFindingsView>;
}

const needsUser = (f: Finding) => !!f.userQuestion && !f.userAnswer;

// One word for the overview: a closed finding is named by how it ended.
const stateLabel = (f: Finding) => (needsUser(f) ? 'waiting on you' : (f.resolution ?? f.state));

// Agents write these, so they load no images.
const written = (label: string, text?: string) =>
  text ? (
    <Field label={label}>
      <Markdown content={text} noImages />
    </Field>
  ) : null;

export function TaskFindings({ findings, failed, view }: TaskFindingsProps) {
  const { expanded, setExpanded, showClosed, setShowClosed } = view;

  if (!findings) {
    return <Text muted>{failed ? "Couldn't load findings." : 'Loading findings...'}</Text>;
  }

  const notClosed = findings.filter((f) => f.state !== 'closed');
  const closed = findings.filter((f) => f.state === 'closed');
  // A finding closed while being read stays on screen.
  const closedShown = showClosed || closed.some((f) => expanded.has(f.id));

  const toggle = (id: string) => {
    const next = new Set(expanded);
    if (!next.delete(id)) next.add(id);
    setExpanded(next);
    // Closing the last one read must not fold the others away.
    if (closedShown) setShowClosed(true);
  };

  const toggleClosed = () => {
    if (closedShown) {
      setExpanded(new Set([...expanded].filter((id) => !closed.some((f) => f.id === id))));
    }
    setShowClosed(!closedShown);
  };

  const row = (f: Finding) => (
    <Disclosure
      key={f.id}
      className={`finding-${f.kind}`}
      open={expanded.has(f.id)}
      onToggle={() => toggle(f.id)}
      summary={
        <>
          {/* The ID's letter and the edge colour show the kind. */}
          <span className="finding-id">{f.id}</span>
          <span className="visually-hidden">{f.kind}</span>
          <span className="visually-hidden">from</span>
          <Badge>{f.fromUser ? 'you' : f.owner}</Badge>
          <Badge fit strong={needsUser(f)}>
            {stateLabel(f)}
          </Badge>
          <span className="finding-what">{f.what}</span>
        </>
      }
    >
      <Text muted small>
        {f.kind} · Owner: {f.owner} · Assignee: {f.assignee}
        {f.fromUser && ' · from your feedback'}
      </Text>
      {f.where && <Field label="Where">{f.where}</Field>}
      {written('What', f.what)}
      {written('Assignee note', f.assigneeNote)}
      {written('Owner note', f.ownerNote)}
      {written('Question', f.userQuestion)}
      {needsUser(f) && <Text small>Answer in your agent session; it can't be answered here.</Text>}
      {written(`Your answer (via ${f.owner})`, f.userAnswer)}
    </Disclosure>
  );

  return (
    <div className="findings-list">
      {failed && (
        <Text muted small>
          Couldn't refresh findings.
        </Text>
      )}
      {/* One keyed list, so that a row closed by a poll is moved and keeps the focus. */}
      {[
        ...notClosed.map(row),
        closed.length > 0 && (
          <Button key="closed-toggle" variant="ghost" onClick={toggleClosed}>
            {closedShown ? 'Hide closed' : `Show ${closed.length} closed`}
          </Button>
        ),
        ...(closedShown ? closed.map(row) : []),
      ]}
    </div>
  );
}
