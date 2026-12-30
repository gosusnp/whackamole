/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useCallback, useRef } from 'preact/hooks';
import { Columns } from './ui/Columns';
import { Text } from './ui/Text';
import { TaskList } from './TaskList';
import type { GroupState } from './TaskList';
import { TaskFilters, isFiltering } from './TaskFilters';
import { useTaskFilter } from '../hooks/useTaskFilter';
import { ALL_TAB } from '../types';
import type { TaskEvent } from '../types';

interface AllTasksProps {
  projects: { id: number; name: string }[];
  taskEvents?: TaskEvent[];
  findingEvents?: TaskEvent[];
  sessionEvents?: TaskEvent[];
}

/** Every project's tasks, grouped by project, under one filter. */
export function AllTasks({ projects, ...events }: AllTasksProps) {
  const [filter, setFilter] = useTaskFilter(ALL_TAB);
  const [states, setStates] = useState<Record<number, GroupState>>({});
  const onState = useCallback((projectId: number, state: GroupState) => {
    setStates((prev) => ({ ...prev, [projectId]: state }));
  }, []);

  const reported = projects.flatMap((project) => states[project.id] ?? []);
  // Only the first load: a project added later must not bring the message back.
  const loaded = useRef(false);
  if (reported.length === projects.length) loaded.current = true;

  const total = reported.reduce((sum, state) => sum + state.total, 0);
  const shown = reported.reduce((sum, state) => sum + state.shown, 0);
  const failed = reported.some((state) => state.failed);
  const filtering = total > 0 && isFiltering(filter);

  return (
    <Columns vertical gap={6}>
      {total > 0 && <TaskFilters filter={filter} onChange={setFilter} />}
      {/* Always present, so that screen readers hear it change. */}
      <Text role="status" className="visually-hidden">
        {filtering ? `${shown} of ${total} tasks shown` : ''}
      </Text>

      {!loaded.current && <Text muted>Loading tasks...</Text>}
      {loaded.current && total === 0 && !failed && <Text muted>No tasks found.</Text>}
      {loaded.current && total > 0 && shown === 0 && <Text muted>No matching tasks.</Text>}

      {projects.map((project) => (
        <TaskList
          key={project.id}
          projectId={project.id}
          projectName={project.name}
          group={{ filter, onState }}
          {...events}
        />
      ))}
    </Columns>
  );
}
