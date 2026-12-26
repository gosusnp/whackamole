/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { StepList, type StepListItem } from './ui/StepList';
import { Text } from './ui/Text';
import type { Finding, Role, Step, TaskAgent } from '../types';

const ROLE_NAMES: Record<Exclude<Role, 'coder'>, string> = {
  reviewer: 'Code',
  ux: 'UX',
  security: 'Security',
  architect: 'Architecture',
  prompt: 'Prompt',
};

const nameOf = (role: Role) => ROLE_NAMES[role as Exclude<Role, 'coder'>];

export interface PlanData {
  steps?: Step[];
  agents?: TaskAgent[];
  /** Unset until loaded, and for a task without findings. */
  findings?: Finding[];
  failed?: boolean;
  /** How many of the task's findings are not closed, loaded or not. */
  unclosed?: number;
}

// Without the findings, "done" would read as nothing left to do.
const isUncounted = ({ agents, findings, failed, unclosed }: PlanData) =>
  !!unclosed && (failed || !findings) && !!agents?.some((a) => a.review === 'done');

// A finished review is not the end of it while its findings are not closed.
function reviewItem(agent: TaskAgent, plan: PlanData): StepListItem {
  const { role, review } = agent;
  const id = `review-${role}`;
  const label = `${nameOf(role)} review`;
  if (review !== 'done') {
    return { id, label, state: review === 'asked' ? 'doing' : 'todo' };
  }
  if (isUncounted(plan)) return { id, label, state: 'attention' };
  // The loaded findings can be stale once none is unclosed: they are not refetched.
  const open =
    plan.unclosed && plan.findings?.filter((f) => f.owner === role && f.state !== 'closed').length;
  if (!open) return { id, label, state: 'done' };
  return {
    id,
    label: `${label} · ${open} unclosed ${open === 1 ? 'finding' : 'findings'}`,
    state: 'attention',
  };
}

/**
 * The plan in the order it is worked: advice, steps, then reviews. The order
 * comes from the purpose, as no time is recorded.
 */
export function planItems(plan: PlanData) {
  const { steps = [], agents = [] } = plan;
  const advice: StepListItem[] = agents
    .filter((a) => a.topic)
    .map((a) => ({
      id: `advice-${a.role}`,
      label: `${nameOf(a.role)} advice: ${a.topic}`,
      state: 'note',
    }));
  const work: StepListItem[] = [
    ...steps.map((s) => ({ id: `step-${s.number}`, label: s.title, state: s.status })),
    ...agents.filter((a) => a.review).map((a) => reviewItem(a, plan)),
  ];
  // Advice never finishes, so only the work counts towards progress.
  return { all: [...advice, ...work], work };
}

export function TaskPlan(plan: PlanData) {
  return (
    <div className="task-plan">
      {/* Agents write the topics: they are shown as plain text. */}
      <StepList items={planItems(plan).all} />
      {isUncounted(plan) && (
        <Text muted small>
          {plan.failed ? "Couldn't load findings." : 'Loading findings...'}
        </Text>
      )}
    </div>
  );
}
