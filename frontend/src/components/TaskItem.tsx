/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useRef, useEffect } from 'preact/hooks';
import { memo } from 'preact/compat';
import { Card } from './ui/Card';
import { Text } from './ui/Text';
import { Heading } from './ui/Heading';
import { Row } from './ui/Row';
import { Button } from './ui/Button';
import { TextArea } from './ui/TextArea';
import { Input } from './ui/Input';
import { Markdown } from './ui/Markdown';
import { TaskStatusBadge } from './TaskStatusBadge';
import { TaskTypeBadge } from './TaskTypeBadge';
import { DeletionProgressBar } from './DeletionProgressBar';
import { TaskFindings } from './TaskFindings';
import { TaskPlan, planItems } from './TaskPlan';
import { TaskSessions } from './TaskSessions';
import { Tabs } from './ui/Tabs';
import { useTaskFindings } from '../hooks/useTaskFindings';
import { useFindingsView } from '../hooks/useFindingsView';
import { useDeletion } from '../contexts/DeletionContext';
import { Edit2, Save, X, Trash2, Undo2, ChevronDown, ChevronUp } from 'lucide-preact';
import { updateTask } from '../api';
import type { Task, FindingSummary, Session } from '../types';

interface TaskItemProps {
  task: Task;
  onUpdate: (taskId: number, updates: Partial<Task>) => void;
  /** Unset for a task without findings. */
  findingSummary?: FindingSummary;
  findingRevision?: number;
  /** Unset for a task no session has registered for. */
  sessions?: Session[];
  sessionsFailed?: boolean;
  /** Filtered out of the list: a hidden card has no size to measure. */
  hidden?: boolean;
  onKeepShownChange?: (taskId: number, keep: boolean) => void;
}

export const TaskItem = memo(function TaskItem({
  task,
  onUpdate,
  findingSummary,
  findingRevision = 0,
  sessions,
  sessionsFailed = false,
  hidden,
  onKeepShownChange,
}: TaskItemProps) {
  const [isEditing, setIsEditing] = useState(false);
  const { startDeletion, cancelDeletion, getDeletion, getFailure } = useDeletion();
  const [isExpanded, setIsExpanded] = useState(false);

  const deletionInfo = getDeletion(task.id);
  const isDeleting = !!deletionInfo;
  const failure = getFailure(task.id);
  const [name, setName] = useState(task.name);
  const [description, setDescription] = useState(task.description || '');
  const [isSaving, setIsSaving] = useState(false);
  const [nameError, setNameError] = useState('');
  // The server's reason, empty if it gave none.
  const [saveError, setSaveError] = useState<string>();
  // One each, so that a change to one field cannot hide another's failure.
  const [statusError, setStatusError] = useState<string>();
  const [typeError, setTypeError] = useState<string>();
  const [hasOverflow, setHasOverflow] = useState(false);
  const descriptionRef = useRef<HTMLDivElement>(null);
  const [tab, setTab] = useState('description');
  const hasPlan = !!task.steps?.length || !!task.agents?.length;
  // Not while editing, so that a draft cannot be tabbed away from.
  const showTabs = (hasPlan || !!findingSummary || !!sessions) && !isEditing;
  // The tab picked can go away, as when a plan is emptied.
  const shownTab =
    showTabs &&
    ((tab === 'plan' && hasPlan) ||
      (tab === 'findings' && findingSummary) ||
      (tab === 'sessions' && sessions))
      ? tab
      : 'description';
  const onDescription = shownTab === 'description';
  // The plan counts the findings left by each reviewer, in its tab label too.
  const reviewOpen = !!findingSummary?.notClosed && !!task.agents?.some((a) => a.review === 'done');
  const needsFindings = !!findingSummary && (!onDescription || reviewOpen);
  const taskFindings = useTaskFindings(task.id, findingRevision, needsFindings);
  const plan = {
    steps: task.steps,
    agents: task.agents,
    findings: findingSummary && taskFindings.findings,
    failed: taskFindings.failed,
    unclosed: findingSummary?.notClosed,
  };
  const { work } = planItems(plan);
  const findingsView = useFindingsView();

  useEffect(() => {
    if (descriptionRef.current && !isEditing && !hidden) {
      const { scrollHeight, clientHeight } = descriptionRef.current;
      setHasOverflow(scrollHeight > clientHeight);
    }
  }, [task.description, isEditing, isExpanded, showTabs, shownTab, hidden]);

  // A draft or a failure, which a filter must not hide.
  const keepShown = isEditing || statusError !== undefined || typeError !== undefined;
  useEffect(() => {
    if (!keepShown) return;
    onKeepShownChange?.(task.id, true);
    return () => onKeepShownChange?.(task.id, false);
  }, [keepShown, task.id, onKeepShownChange]);

  // A change from elsewhere makes the message stale.
  useEffect(() => setStatusError(undefined), [task.status]);
  useEffect(() => setTypeError(undefined), [task.type]);

  const handleSave = async () => {
    setSaveError(undefined);
    if (description === (task.description || '') && name === task.name) {
      setIsEditing(false);
      setNameError('');
      return;
    }

    if (!name.trim()) {
      setNameError('Task name cannot be empty');
      return;
    }
    setNameError('');

    setIsSaving(true);
    try {
      const updates = {
        name: name,
        description: description,
      };

      const response = await updateTask(task.id, updates);

      if (response.ok) {
        // The server may save the text in another form than it was sent.
        const saved = (await response.json()) as Task;
        setName(saved.name);
        setDescription(saved.description || '');
        onUpdate(task.id, { name: saved.name, description: saved.description });
        setIsEditing(false);
        setNameError('');
      } else {
        setSaveError((await response.text()).trim());
      }
    } catch (err) {
      console.error('Error updating task:', err);
      setSaveError('');
    } finally {
      setIsSaving(false);
    }
  };

  const handleDeleteStart = () => startDeletion(task.id, task.projectId);
  const handleDeleteCancel = () => cancelDeletion(task.id);

  const handleCancel = () => {
    setName(task.name);
    setDescription(task.description || '');
    setIsEditing(false);
    setNameError('');
    setSaveError(undefined);
  };

  const cardHeader = (
    <Row justify="between">
      <Row gap={2}>
        <Text muted small className="text-mono">
          #{task.id}
        </Text>
        <TaskTypeBadge
          task={task}
          onTypeUpdate={(newType) => onUpdate(task.id, { type: newType })}
          onFailure={setTypeError}
        />
      </Row>
      <TaskStatusBadge
        task={task}
        onStatusUpdate={(newStatus) => onUpdate(task.id, { status: newStatus })}
        onFailure={setStatusError}
      />
    </Row>
  );

  const descriptionView = (
    <div>
      {isEditing ? (
        <TextArea
          value={description}
          onValueChange={setDescription}
          placeholder="Add description..."
        />
      ) : task.description ? (
        <div className="card-description-container">
          <div ref={descriptionRef} className={!isExpanded ? 'card-description-collapsed' : ''}>
            <Markdown content={task.description} />
          </div>
          {!isExpanded && hasOverflow && <div className="card-description-fade" />}
        </div>
      ) : (
        <Text muted>No description provided.</Text>
      )}
    </div>
  );

  const isTerminal = task.status === 'completed' || task.status === 'closed';

  return (
    <Card
      title={cardHeader}
      className={`${isDeleting ? 'card-destructive' : ''} ${isTerminal ? 'card-recession' : ''} card-type-container card-type-${task.type}`}
    >
      {' '}
      {isDeleting && deletionInfo && (
        <div className="card-deletion-overlay">
          <Text className="card-deletion-text">Task will be deleted</Text>
          <Button
            variant="primary"
            onClick={handleDeleteCancel}
            disabled={deletionInfo.sent}
            aria-label="Undo delete"
            className="btn-destructive-large"
          >
            <Undo2 size={16} className="btn-icon-leading" />
            UNDO DELETION
          </Button>
          <DeletionProgressBar
            taskId={task.id}
            startTime={deletionInfo.startTime}
            position="top"
            className="deletion-bar-thick"
          />
        </div>
      )}
      <div className="task-body">
        {failure !== undefined && (
          <Text role="alert" className="text-error">
            Couldn't delete this task. {failure}
          </Text>
        )}
        {saveError !== undefined && (
          <Text role="alert" className="text-error">
            Couldn't save this task. {saveError}
          </Text>
        )}
        {statusError !== undefined && (
          <Text role="alert" className="text-error">
            Couldn't change the status. {statusError}
          </Text>
        )}
        {typeError !== undefined && (
          <Text role="alert" className="text-error">
            Couldn't change the type. {typeError}
          </Text>
        )}
        <Row justify="between" items="start" gap={4}>
          <div className="task-title">
            {isEditing ? (
              <>
                <Input value={name} onValueChange={setName} placeholder="Task name" />
                {nameError && (
                  <Text small muted>
                    {nameError}
                  </Text>
                )}
              </>
            ) : (
              <Heading level={3} noMargin>
                {task.name}
              </Heading>
            )}
          </div>

          <div className="task-actions">
            {isEditing ? (
              <>
                <Button
                  variant="ghost"
                  onClick={handleSave}
                  disabled={isSaving}
                  aria-label="Save task"
                >
                  <Save size={14} />
                </Button>
                <Button
                  variant="ghost"
                  onClick={handleCancel}
                  disabled={isSaving}
                  aria-label="Cancel edit"
                >
                  <X size={14} />
                </Button>
              </>
            ) : (
              <>
                {onDescription && task.description && (hasOverflow || isExpanded) && (
                  <Button
                    variant="ghost"
                    onClick={() => setIsExpanded(!isExpanded)}
                    aria-label={isExpanded ? 'Collapse description' : 'Expand description'}
                  >
                    {isExpanded ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
                  </Button>
                )}
                <Button
                  variant="ghost"
                  onClick={() => {
                    setTab('description');
                    setIsEditing(true);
                  }}
                  aria-label="Edit task"
                >
                  <Edit2 size={14} />
                </Button>
                <Button
                  variant="ghost"
                  onClick={handleDeleteStart}
                  aria-label="Delete task"
                  className="btn-ghost-danger"
                >
                  <Trash2 size={14} />
                </Button>
              </>
            )}
          </div>
        </Row>

        {showTabs ? (
          <Tabs
            compact
            label={`Task #${task.id} views`}
            value={shownTab}
            onValueChange={setTab}
            items={[
              { id: 'description', label: 'Description', content: descriptionView },
              ...(hasPlan
                ? [
                    {
                      id: 'plan',
                      label: work.length
                        ? `Plan (${work.filter((w) => w.state === 'done').length} of ${work.length} ${
                            work.length === 1 ? 'step' : 'steps'
                          })`
                        : 'Plan',
                      content: <TaskPlan {...plan} />,
                    },
                  ]
                : []),
              ...(findingSummary
                ? [
                    {
                      id: 'findings',
                      label: findingSummary.notClosed
                        ? `Findings (${findingSummary.notClosed})`
                        : 'Findings (all closed)',
                      extra: findingSummary.needsUser > 0 && (
                        <span className="tabs-note">
                          · {findingSummary.needsUser} waiting on you
                        </span>
                      ),
                      content: <TaskFindings {...taskFindings} view={findingsView} />,
                    },
                  ]
                : []),
              ...(sessions
                ? [
                    {
                      id: 'sessions',
                      label: `Sessions (${sessions.length})`,
                      content: <TaskSessions sessions={sessions} failed={sessionsFailed} />,
                    },
                  ]
                : []),
            ]}
          />
        ) : (
          descriptionView
        )}
      </div>
    </Card>
  );
});
