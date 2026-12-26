/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Badge } from './ui/Badge';
import { Field } from './ui/Field';
import { StepList } from './ui/StepList';
import { Text } from './ui/Text';
import type { Finding, Step, TaskAgent } from '../types';

interface TaskPlanProps {
  steps?: Step[];
  agents?: TaskAgent[];
  /** Unset until loaded, and for a task without findings. */
  findings?: Finding[];
  failed?: boolean;
  /** How many of the task's findings are not closed, loaded or not. */
  unclosed?: number;
}

// A finished review is not the end of it while its findings are not closed.
function reviewLabel({ role, review }: TaskAgent, findings: Finding[] = []) {
  if (review !== 'done') return review;
  const unclosed = findings.filter((f) => f.owner === role && f.state !== 'closed').length;
  if (!unclosed) return review;
  return `done, ${unclosed} unclosed ${unclosed === 1 ? 'finding' : 'findings'}`;
}

export function TaskPlan({ steps, agents, findings, failed, unclosed }: TaskPlanProps) {
  // Without the findings, "done" would read as nothing left to do.
  const uncounted =
    !!unclosed && (failed || !findings) && !!agents?.some((a) => a.review === 'done');

  return (
    <div className="task-plan">
      {!!steps?.length && (
        <Field label="Steps">
          <StepList items={steps.map((s) => ({ id: s.number, label: s.title, state: s.status }))} />
        </Field>
      )}
      {!!agents?.length && (
        <Field label="Agents">
          {/* Agents write the topics: they are shown as plain text. */}
          <ul className="agent-list">
            {agents.map((agent) => (
              <li key={agent.role} className="agent-row">
                <Badge>{agent.role}</Badge>
                <span className="agent-status">
                  {agent.topic && <span>Consulted: {agent.topic}</span>}
                  {agent.review && <span>Review: {reviewLabel(agent, findings)}</span>}
                </span>
              </li>
            ))}
          </ul>
          {uncounted && (
            <Text muted small>
              {failed ? "Couldn't load findings." : 'Loading findings...'}
            </Text>
          )}
        </Field>
      )}
    </div>
  );
}
