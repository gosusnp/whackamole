/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useCallback, useRef } from 'preact/hooks';
import { Columns, Column } from './ui/Columns';
import { Text } from './ui/Text';
import { Row } from './ui/Row';
import { Heading } from './ui/Heading';
import { Button } from './ui/Button';
import { TaskItem } from './TaskItem';
import { TaskFilters, NO_FILTER, isFiltering, matchesFilter } from './TaskFilters';
import type { TaskFilter } from './TaskFilters';
import { CreateTaskDialog } from './CreateTaskDialog';
import { CleanupTasksDialog } from './CleanupTasksDialog';
import { CrewSettingsDialog } from './CrewSettingsDialog';
import { useDeletion } from '../contexts/DeletionContext';
import { useFindingSummaries } from '../hooks/useFindingSummaries';
import { useTaskSessions } from '../hooks/useTaskSessions';
import { useTaskFilter } from '../hooks/useTaskFilter';
import type { Task, TaskEvent } from '../types';

/** What a list tells the view that groups it, once loaded. */
export interface GroupState {
  total: number;
  shown: number;
  failed: boolean;
}

interface TaskListProps {
  projectId: number;
  projectName?: string;
  /** The task changes of one poll, oldest first. */
  taskEvents?: TaskEvent[];
  /** The tasks whose findings changed in one poll. */
  findingEvents?: TaskEvent[];
  /** The tasks whose sessions changed in one poll. */
  sessionEvents?: TaskEvent[];
  /**
   * Makes the list one project's group among others: the filter is the view's,
   * and the list hides itself when it has nothing to show.
   */
  group?: {
    filter: TaskFilter;
    onState: (projectId: number, state: GroupState) => void;
  };
}

export function TaskList({
  projectId,
  projectName,
  taskEvents,
  findingEvents,
  sessionEvents,
  group,
}: TaskListProps) {
  const findings = useFindingSummaries(projectId, findingEvents);
  const sessions = useTaskSessions(projectId, sessionEvents);
  const [fetchedTasks, setTasks] = useState<Task[]>([]);
  const { deletedIds, commitProject, getDeletion, getFailure } = useDeletion();
  const tasks = fetchedTasks.filter((t) => !deletedIds.has(t.id));
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pendingTaskIds, setPendingTaskIds] = useState<Set<number>>(new Set());
  const [ownFilter, setFilter] = useTaskFilter(projectId);
  const filter = group?.filter ?? ownFilter;
  const [keptIds, setKeptIds] = useState<Set<number>>(new Set());

  // Use a ref to track the current tasks list without making it a dependency of effects
  const tasksRef = useRef<Task[]>(tasks);
  useEffect(() => {
    tasksRef.current = tasks;
  }, [tasks]);

  const fetchTasks = (signal?: AbortSignal) => {
    // We only show loading on initial fetch
    if (tasks.length === 0) setLoading(true);
    setError(null);
    fetch(`/api/tasks?projectId=${projectId}`, { signal })
      .then((res) => {
        if (!res.ok) throw new Error('Failed to fetch tasks');
        return res.json();
      })
      .then((data) => {
        setTasks(data || []);
        setLoading(false);
        setPendingTaskIds(new Set());
      })
      .catch((err) => {
        if (err.name === 'AbortError') return;
        console.error('Error fetching tasks:', err);
        setError('Failed to load tasks. Please refresh.');
        setLoading(false);
      });
  };

  useEffect(() => {
    const controller = new AbortController();
    fetchTasks(controller.signal);
    return () => controller.abort();
  }, [projectId]);

  useEffect(() => {
    // One change per task: the last, except that a task not listed yet stays new when updated.
    const changes = new Map<number, string>();
    for (const event of taskEvents ?? []) {
      if (event.projectId !== projectId) continue;
      const isNew =
        changes.get(event.taskId) === 'create' &&
        !tasksRef.current.some((t) => t.id === event.taskId);
      if (event.operation === 'update' && isNew) continue;
      changes.set(event.taskId, event.operation);
    }

    for (const [taskId, operation] of changes) {
      if (operation === 'update') {
        fetch(`/api/tasks/${taskId}`)
          .then((res) => (res.ok ? res.json() : null))
          .then((updatedTask) => {
            if (updatedTask) {
              setTasks((prev) =>
                prev.some((t) => t.id === updatedTask.id)
                  ? prev.map((t) => (t.id === updatedTask.id ? updatedTask : t))
                  : [updatedTask, ...prev],
              );
            }
          })
          .catch((err) => console.error('Error fetching updated task:', err));
      } else if (operation === 'create') {
        if (!tasksRef.current.some((t) => t.id === taskId)) {
          setPendingTaskIds((prev) => new Set(prev).add(taskId));
        }
      } else if (operation === 'delete') {
        setTasks((prev) => prev.filter((t) => t.id !== taskId));
        setPendingTaskIds((prev) => {
          const next = new Set(prev);
          next.delete(taskId);
          return next;
        });
      }
    }
  }, [taskEvents, projectId]);

  // The controls go with the last task, so nothing could clear a filter left on.
  // Before a successful load there are no tasks either, and the saved filter must stay.
  const isEmpty = !loading && !error && tasks.length === 0;
  useEffect(() => {
    if (isEmpty) setFilter(NO_FILTER);
  }, [isEmpty, setFilter]);

  // Leaving the tab that shows the list confirms its pending deletions.
  useEffect(() => () => commitProject(projectId), [projectId, commitProject]);

  const handleUpdate = useCallback((taskId: number, updates: Partial<Task>) => {
    setTasks((prevTasks) =>
      prevTasks.map((task) => (task.id === taskId ? { ...task, ...updates } : task)),
    );
  }, []);

  const handleKeepShownChange = useCallback((taskId: number, keep: boolean) => {
    setKeptIds((prev) => {
      const next = new Set(prev);
      if (keep) next.add(taskId);
      else next.delete(taskId);
      return next;
    });
  }, []);

  const handleTaskCreated = () => {
    fetchTasks();
  };

  const handleTasksCleaned = () => {
    fetchTasks();
  };

  // A creation can be reported for a task already listed: the history replays the
  // last hour, in any order with the list loading.
  const newCount = [...pendingTaskIds].filter((id) => !tasks.some((t) => t.id === id)).length;

  const filtering = tasks.length > 0 && isFiltering(filter);
  // A card stays whatever the filter while it holds something not to lose sight of:
  // a draft, an undo or a failure.
  const shownIds = new Set(
    tasks
      .filter(
        (t) =>
          matchesFilter(t, filter) ||
          keptIds.has(t.id) ||
          getDeletion(t.id) ||
          getFailure(t.id) !== undefined,
      )
      .map((t) => t.id),
  );
  const count = filtering ? `${shownIds.size} of ${tasks.length}` : `${tasks.length}`;

  const onState = group?.onState;
  const total = tasks.length;
  const shown = shownIds.size;
  useEffect(() => {
    if (!loading) onState?.(projectId, { total, shown, failed: error !== null });
  }, [onState, projectId, loading, total, shown, error]);

  // A group says it is loading through its view, once for all.
  if (loading) return group ? null : <Text muted>Loading tasks...</Text>;
  if (error) {
    if (!group) return <Text muted>{error}</Text>;
    return (
      <Columns vertical gap={4}>
        <Heading level={2} noMargin>
          {projectName}
        </Heading>
        <Text muted>{error}</Text>
      </Columns>
    );
  }

  const notices = (
    <>
      {newCount > 0 && (
        <Button variant="ghost" onClick={() => fetchTasks()} className="btn-link">
          {newCount} new task{newCount > 1 ? 's' : ''} available. Refresh?
        </Button>
      )}
      {findings.unavailable && (
        <Text muted small>
          Couldn't load findings.
        </Text>
      )}
      {sessions.unavailable && (
        <Text muted small>
          Couldn't load sessions.
        </Text>
      )}
    </>
  );

  const cards = (
    <Columns vertical gap={4}>
      {tasks.map((task) => (
        <Column key={task.id} hidden={!shownIds.has(task.id)}>
          <TaskItem
            task={task}
            onUpdate={handleUpdate}
            hidden={!shownIds.has(task.id)}
            onKeepShownChange={handleKeepShownChange}
            findingSummary={findings.summaries?.get(task.id)}
            findingRevision={findings.revisions[task.id] ?? 0}
            sessions={sessions.byTask?.get(task.id)}
            sessionsFailed={sessions.failed}
          />
        </Column>
      ))}
    </Columns>
  );

  if (group) {
    const nothingToShow = shown === 0 && newCount === 0;
    return (
      <Column hidden={nothingToShow && !findings.unavailable && !sessions.unavailable}>
        <Columns vertical gap={4}>
          <Row items="center" gap={4}>
            <Heading level={2} noMargin>
              {projectName} ({count})
            </Heading>
            {notices}
          </Row>
          {cards}
        </Columns>
      </Column>
    );
  }

  const hasDoneTasks = tasks.some((t) => t.status === 'completed' || t.status === 'closed');

  return (
    <Columns vertical gap={6}>
      <Row justify="between" items="center">
        <Row items="center" gap={4} fullWidth={false}>
          <Heading level={2} noMargin>
            Tasks ({count})
          </Heading>
          {notices}
        </Row>
        <Row gap={2} fullWidth={false}>
          {hasDoneTasks && (
            <CleanupTasksDialog projectId={projectId} onTasksCleaned={handleTasksCleaned} />
          )}
          <CrewSettingsDialog projectId={projectId} projectName={projectName} />
          <CreateTaskDialog projectId={projectId} onTaskCreated={handleTaskCreated} />
        </Row>
      </Row>

      {tasks.length > 0 && <TaskFilters filter={filter} onChange={setFilter} />}
      {/* Always present, so that screen readers hear it change. */}
      <Text role="status" className="visually-hidden">
        {filtering ? `${count} tasks shown` : ''}
      </Text>

      {tasks.length > 0 && shownIds.size === 0 && <Text muted>No matching tasks.</Text>}

      {tasks.length === 0 ? <Text muted>No tasks found.</Text> : cards}
    </Columns>
  );
}
