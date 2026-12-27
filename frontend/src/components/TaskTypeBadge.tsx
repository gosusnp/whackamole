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
  /** Why a change failed, empty if the server did not say; unset on a new pick or a dismissed menu. */
  onFailure: (reason: string | undefined) => void;
}

const TYPE_OPTIONS = TASK_TYPES.map((value) => ({ value, label: value }));

export function TaskTypeBadge({ task, onTypeUpdate, onFailure }: TaskTypeBadgeProps) {
  const [isUpdating, setIsUpdating] = useState(false);
  const [isOpen, setIsOpen] = useState(false);

  const handleTypeChange = async (newType: string) => {
    onFailure(undefined);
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
        onFailure((await response.text()).trim());
      }
    } catch (err) {
      console.error('Error updating task type:', err);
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
        <button className={`btn-ghost badge-${task.type}`} disabled={isUpdating}>
          {TYPE_OPTIONS.find((opt) => opt.value === task.type)?.label || task.type}
        </button>
      }
    >
      <ToggleGroup value={task.type} onValueChange={handleTypeChange} items={TYPE_OPTIONS} />
    </Popover>
  );
}
