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
}

const STATUS_OPTIONS = TASK_STATUSES.map((value) => ({ value, label: STATUS_LABELS[value] }));

export function TaskStatusBadge({ task, onStatusUpdate }: TaskStatusBadgeProps) {
  const [isUpdating, setIsUpdating] = useState(false);
  const [isOpen, setIsOpen] = useState(false);

  const handleStatusChange = async (newStatus: string) => {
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
        console.error('Failed to update task status');
      }
    } catch (err) {
      console.error('Error updating task status:', err);
    } finally {
      setIsUpdating(false);
    }
  };

  return (
    <Popover
      open={isOpen}
      onOpenChange={setIsOpen}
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
