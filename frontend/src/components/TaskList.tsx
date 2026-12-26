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
import { CreateTaskDialog } from './CreateTaskDialog';
import { CleanupTasksDialog } from './CleanupTasksDialog';
import { AgentCommandsDialog } from './AgentCommandsDialog';
import { useDeletion } from '../contexts/DeletionContext';
import { useFindingSummaries } from '../hooks/useFindingSummaries';
import type { Task, TaskEvent } from '../types';

interface TaskListProps {
  projectId: number;
  projectName?: string;
  /** The task changes of one poll, oldest first. */
  taskEvents?: TaskEvent[];
  /** The tasks whose findings changed in one poll. */
  findingEvents?: TaskEvent[];
}

export function TaskList({ projectId, projectName, taskEvents, findingEvents }: TaskListProps) {
  const findings = useFindingSummaries(projectId, findingEvents);
  const [fetchedTasks, setTasks] = useState<Task[]>([]);
  const { deletedIds, commitProject } = useDeletion();
  const tasks = fetchedTasks.filter((t) => !deletedIds.has(t.id));
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pendingTaskIds, setPendingTaskIds] = useState<Set<number>>(new Set());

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

  // Leaving the project's tab confirms its pending deletions.
  useEffect(() => () => commitProject(projectId), [projectId, commitProject]);

  const handleUpdate = useCallback((taskId: number, updates: Partial<Task>) => {
    setTasks((prevTasks) =>
      prevTasks.map((task) => (task.id === taskId ? { ...task, ...updates } : task)),
    );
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

  if (loading) return <Text muted>Loading tasks...</Text>;
  if (error) return <Text muted>{error}</Text>;

  const hasDoneTasks = tasks.some((t) => t.status === 'completed' || t.status === 'closed');

  return (
    <Columns vertical gap={6}>
      <Row justify="between" items="center">
        <Row items="center" gap={4} fullWidth={false}>
          <Heading level={2} noMargin>
            Tasks ({tasks.length})
          </Heading>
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
        </Row>
        <Row gap={2} fullWidth={false}>
          {hasDoneTasks && (
            <CleanupTasksDialog projectId={projectId} onTasksCleaned={handleTasksCleaned} />
          )}
          <AgentCommandsDialog projectId={projectId} projectName={projectName} />
          <CreateTaskDialog projectId={projectId} onTaskCreated={handleTaskCreated} />
        </Row>
      </Row>

      {tasks.length === 0 ? (
        <Text muted>No tasks found.</Text>
      ) : (
        <Columns vertical gap={4}>
          {tasks.map((task) => (
            <Column key={task.id}>
              <TaskItem
                task={task}
                onUpdate={handleUpdate}
                findingSummary={findings.summaries?.get(task.id)}
                findingRevision={findings.revisions[task.id] ?? 0}
              />
            </Column>
          ))}
        </Columns>
      )}
    </Columns>
  );
}
