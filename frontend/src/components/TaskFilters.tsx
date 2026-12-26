/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useRef } from 'preact/hooks';
import { ChevronDown } from 'lucide-preact';
import { Columns } from './ui/Columns';
import { Row } from './ui/Row';
import { Input } from './ui/Input';
import { Button } from './ui/Button';
import { ToggleGroup } from './ui/ToggleGroup';
import { Popover } from './ui/Popover';
import { RemovableChip } from './ui/RemovableChip';
import { Text } from './ui/Text';
import { STATUS_LABELS, TASK_STATUSES, TASK_TYPES } from '../types';
import type { Task } from '../types';

export interface TaskFilter {
  query: string;
  /** Empty, like types, lets every task through. */
  statuses: string[];
  types: string[];
}

export const NO_FILTER: TaskFilter = { query: '', statuses: [], types: [] };

export const isFiltering = ({ query, statuses, types }: TaskFilter) =>
  query.trim() !== '' || statuses.length > 0 || types.length > 0;

export function matchesFilter(task: Task, { query, statuses, types }: TaskFilter) {
  if (statuses.length > 0 && !statuses.includes(task.status)) return false;
  if (types.length > 0 && !types.includes(task.type)) return false;
  const needle = query.trim().toLowerCase();
  return [`#${task.id}`, task.name, task.description || ''].some((text) =>
    text.toLowerCase().includes(needle),
  );
}

const statusItems = TASK_STATUSES.map((value) => ({ value, label: STATUS_LABELS[value] }));
const typeItems = TASK_TYPES.map((value) => ({ value, label: value }));

interface TaskFiltersProps {
  filter: TaskFilter;
  onChange: (filter: TaskFilter) => void;
}

export function TaskFilters({ filter, onChange }: TaskFiltersProps) {
  const searchRef = useRef<HTMLInputElement>(null);

  const clear = () => {
    onChange(NO_FILTER);
    // The button goes away: keep the keyboard focus on the filters.
    searchRef.current?.focus();
  };

  // In the order of the panel, not of the clicks.
  const active = [
    ...statusItems.filter((item) => filter.statuses.includes(item.value)),
    ...typeItems.filter((item) => filter.types.includes(item.value)),
  ];

  const remove = (value: string, chip: HTMLElement) => {
    const neighbour = chip.nextElementSibling ?? chip.previousElementSibling;
    if (neighbour instanceof HTMLElement) neighbour.focus();
    else searchRef.current?.focus();
    onChange({
      ...filter,
      statuses: filter.statuses.filter((status) => status !== value),
      types: filter.types.filter((type) => type !== value),
    });
  };

  return (
    <Columns vertical gap={2}>
      <Row gap={2}>
        <Input
          type="search"
          value={filter.query}
          onValueChange={(query) => onChange({ ...filter, query })}
          placeholder="Search tasks"
          aria-label="Search tasks"
          inputRef={searchRef}
        />
        <Popover
          align="end"
          label="Filter tasks"
          trigger={
            // A plain button: Radix needs its ref, which Button does not pass on.
            <button type="button" className="btn-base btn-secondary filter-trigger">
              Filter
              <ChevronDown size={14} />
            </button>
          }
        >
          <Columns vertical gap={2} className="filter-panel">
            <Text small bold>
              Status
            </Text>
            <ToggleGroup
              type="multiple"
              label="Status"
              items={statusItems}
              value={filter.statuses}
              onValueChange={(statuses) => onChange({ ...filter, statuses })}
            />
            <Text small bold>
              Type
            </Text>
            <ToggleGroup
              type="multiple"
              label="Type"
              items={typeItems}
              value={filter.types}
              onValueChange={(types) => onChange({ ...filter, types })}
            />
          </Columns>
        </Popover>
      </Row>
      {active.length > 0 && (
        <div className="active-filters">
          {/* Chips only: removing one moves the focus to a sibling. */}
          <div className="removable-chips">
            {active.map(({ value, label }) => (
              <RemovableChip
                key={value}
                value={value}
                label={label}
                onRemove={(chip) => remove(value, chip)}
              />
            ))}
          </div>
          <Button variant="ghost" onClick={clear} className="btn-link active-filters-clear">
            Clear filters
          </Button>
        </div>
      )}
    </Columns>
  );
}
