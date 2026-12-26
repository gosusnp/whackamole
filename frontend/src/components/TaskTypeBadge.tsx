/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import { Popover } from './ui/Popover';
import { ToggleGroup } from './ui/ToggleGroup';
import { updateTask } from '../api';
import { TASK_TYPES, type Task, type TaskType } from '../types';

interface TaskTypeBadgeProps {
  task: Task;
  onTypeUpdate: (newType: TaskType) => void;
}

const TYPE_OPTIONS = TASK_TYPES.map((value) => ({ value, label: value }));

export function TaskTypeBadge({ task, onTypeUpdate }: TaskTypeBadgeProps) {
  const [isUpdating, setIsUpdating] = useState(false);
  const [isOpen, setIsOpen] = useState(false);

  const handleTypeChange = async (newType: string) => {
    if (newType === task.type) {
      setIsOpen(false);
      return;
    }

    setIsUpdating(true);
    setIsOpen(false);

    try {
      const updates = {
        type: newType as TaskType,
      };

      const response = await updateTask(task.id, updates);

      if (response.ok) {
        onTypeUpdate(newType as TaskType);
      } else {
        console.error('Failed to update task type');
      }
    } catch (err) {
      console.error('Error updating task type:', err);
    } finally {
      setIsUpdating(false);
    }
  };

  return (
    <Popover
      open={isOpen}
      onOpenChange={setIsOpen}
      trigger={
        <button className={`btn-ghost badge-${task.type}`} disabled={isUpdating}>
          {TYPE_OPTIONS.find((opt) => opt.value === task.type)?.label || task.type}
        </button>
      }
    >
      <ToggleGroup value={task.type} onValueChange={handleTypeChange} items={TYPE_OPTIONS} />
    </Popover>
  );
}
