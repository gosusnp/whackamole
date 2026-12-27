/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import { Popover } from './ui/Popover';
import { ToggleGroup } from './ui/ToggleGroup';
import { updateTask } from '../api';
import { TASK_STATUSES, STATUS_LABELS, type Task, type TaskStatus } from '../types';

interface TaskStatusBadgeProps {
  task: Task;
  onStatusUpdate: (newStatus: TaskStatus) => void;
  /** Why a change failed, empty if the server did not say; unset on a new pick or a dismissed menu. */
  onFailure: (reason: string | undefined) => void;
}

const STATUS_OPTIONS = TASK_STATUSES.map((value) => ({ value, label: STATUS_LABELS[value] }));

export function TaskStatusBadge({ task, onStatusUpdate, onFailure }: TaskStatusBadgeProps) {
  const [isUpdating, setIsUpdating] = useState(false);
  const [isOpen, setIsOpen] = useState(false);

  const handleStatusChange = async (newStatus: string) => {
    onFailure(undefined);
    if (newStatus === task.status) {
      setIsOpen(false);
      return;
    }

    setIsUpdating(true);
    setIsOpen(false); // Close immediately for a smoother UI

    try {
      const updates = {
        status: newStatus as TaskStatus,
      };

      const response = await updateTask(task.id, updates);

      if (response.ok) {
        onStatusUpdate(newStatus as TaskStatus);
      } else {
        onFailure((await response.text()).trim());
      }
    } catch (err) {
      console.error('Error updating task status:', err);
      onFailure('');
    } finally {
      setIsUpdating(false);
    }
  };

  return (
    <Popover
      open={isOpen}
      onOpenChange={(open) => {
        // On dismissal, as picking the current value is never reported. Not on
        // opening: a filter could then hide the card from under its menu.
        if (!open) onFailure(undefined);
        setIsOpen(open);
      }}
      trigger={
        <button className={`btn-ghost badge-status-${task.status}`} disabled={isUpdating}>
          {STATUS_OPTIONS.find((opt) => opt.value === task.status)?.label || task.status}
        </button>
      }
    >
      <ToggleGroup value={task.status} onValueChange={handleStatusChange} items={STATUS_OPTIONS} />
    </Popover>
  );
}
