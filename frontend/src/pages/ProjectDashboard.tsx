/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useCallback } from 'preact/hooks';
import { Tabs } from '../components/ui/Tabs';
import { TaskList } from '../components/TaskList';
import { AllTasks } from '../components/AllTasks';
import { Page } from '../components/ui/Page';
import { Brand } from '../components/ui/Brand';
import { Spacer } from '../components/ui/Spacer';
import { EmptyState } from '../components/ui/EmptyState';
import { Text } from '../components/ui/Text';
import { Row } from '../components/ui/Row';
import { Button } from '../components/ui/Button';
import { CreateProjectDialog } from '../components/CreateProjectDialog';
import { DeleteProjectDialog } from '../components/DeleteProjectDialog';
import { ConfigDialog } from '../components/ConfigDialog';
import { Dialog } from '../components/ui/Dialog';
import { WhacAMole } from '../components/WhacAMole';
import { Sun, Moon } from 'lucide-preact';
import { useDeletion } from '../contexts/DeletionContext';
import { useHistoryPolling } from '../hooks/useHistoryPolling';
import { ALL_TAB } from '../types';
import type { TaskEvent } from '../types';

interface Project {
  id: number;
  name: string;
  key: string;
}

export function ProjectDashboard() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [theme, setTheme] = useState<'light' | 'dark'>('dark');
  const [selectedProjectId, setSelectedProjectId] = useState<string | undefined>(
    localStorage.getItem('whack-last-project-id') || undefined,
  );
  const [notifications, setNotifications] = useState<Record<number, number>>({});
  const [taskEvents, setTaskEvents] = useState<TaskEvent[]>();
  const [findingEvents, setFindingEvents] = useState<TaskEvent[]>();
  const [sessionEvents, setSessionEvents] = useState<TaskEvent[]>();
  const [isGameOpen, setIsGameOpen] = useState(false);

  const fetchProjects = useCallback(
    async (selectId?: string) => {
      try {
        const res = await fetch('/api/projects');
        if (!res.ok) throw new Error('Failed to fetch projects');
        const data = await res.json();
        const projectList = (data || []) as Project[];
        setProjects(projectList);
        setError(null);

        if (selectId) {
          setSelectedProjectId(selectId);
          localStorage.setItem('whack-last-project-id', selectId);
        } else if (projectList.length > 0) {
          const currentExists =
            selectedProjectId === ALL_TAB ||
            projectList.some((p) => String(p.id) === selectedProjectId);
          if (!currentExists) {
            const firstId = String(projectList[0].id);
            setSelectedProjectId(firstId);
            localStorage.setItem('whack-last-project-id', firstId);
          }
        } else {
          setSelectedProjectId(undefined);
          localStorage.removeItem('whack-last-project-id');
        }

        setLoading(false);
      } catch (err) {
        console.error('Error fetching projects:', err);
        setError('Failed to load projects. Please refresh.');
        setLoading(false);
      }
    },
    [selectedProjectId],
  );

  const handleProjectEvent = useCallback(() => {
    fetchProjects();
  }, [fetchProjects]);

  const { isSentHere } = useDeletion();
  const handleNotification = useCallback(
    (pid: number, taskId: number, operation: string) => {
      // Leaving a tab deletes its pending tasks: that is not news about it.
      if (operation === 'delete' && isSentHere(taskId)) return;
      setNotifications((prev) => ({
        ...prev,
        [pid]: (prev[pid] || 0) + 1,
      }));
    },
    [isSentHere],
  );

  useHistoryPolling(
    selectedProjectId,
    setTaskEvents,
    handleProjectEvent,
    handleNotification,
    setFindingEvents,
    setSessionEvents,
  );

  useEffect(() => {
    if (selectedProjectId) {
      setNotifications((prev) => {
        if (!prev[Number(selectedProjectId)]) return prev;
        const next = { ...prev };
        delete next[Number(selectedProjectId)];
        return next;
      });
    }
  }, [selectedProjectId]);

  useEffect(() => {
    const savedTheme = localStorage.getItem('whack-theme') as 'light' | 'dark' | null;
    const systemTheme = window.matchMedia('(prefers-color-scheme: dark)').matches
      ? 'dark'
      : 'light';
    const initialTheme = savedTheme || systemTheme;

    setTheme(initialTheme);
    if (initialTheme === 'dark') {
      document.documentElement.classList.add('dark');
    } else {
      document.documentElement.classList.remove('dark');
    }
  }, []);

  const handleTabChange = (id: string) => {
    setSelectedProjectId(id);
    localStorage.setItem('whack-last-project-id', id);
  };

  const toggleTheme = () => {
    const newTheme = theme === 'light' ? 'dark' : 'light';
    setTheme(newTheme);
    localStorage.setItem('whack-theme', newTheme);

    if (newTheme === 'dark') {
      document.documentElement.classList.add('dark');
    } else {
      document.documentElement.classList.remove('dark');
    }
  };

  useEffect(() => {
    fetchProjects();
  }, []);

  if (loading)
    return (
      <Page plain>
        <Text muted>Loading projects...</Text>
      </Page>
    );
  // A failed refresh keeps the view: replacing it would send pending deletions.
  if (error && projects.length === 0)
    return (
      <Page plain>
        <Text muted>{error}</Text>
      </Page>
    );

  const handleProjectDeleted = () => {
    fetchProjects();
  };

  const projectTabs = projects.map((project) => ({
    id: String(project.id),
    label: project.name,
    notificationCount: notifications[project.id],
    content: (
      <TaskList
        projectId={project.id}
        projectName={project.name}
        taskEvents={taskEvents}
        findingEvents={findingEvents}
        sessionEvents={sessionEvents}
      />
    ),
    extra: (
      <DeleteProjectDialog
        projectId={project.id}
        projectName={project.name}
        onProjectDeleted={handleProjectDeleted}
      />
    ),
  }));

  const allTab = {
    id: ALL_TAB,
    label: 'All projects',
    content: (
      <AllTasks
        projects={projects}
        taskEvents={taskEvents}
        findingEvents={findingEvents}
        sessionEvents={sessionEvents}
      />
    ),
  };

  const handleProjectCreated = (newId: string) => {
    fetchProjects(newId);
  };

  return (
    <Page>
      <Row justify="between" items="center" className="page-header">
        <Brand
          name="whackAmole"
          logo="/favicon.png"
          label="Play Whac-A-Mole"
          onClick={() => setIsGameOpen(true)}
        />
        <Spacer />
        <Row items="center" gap={2} fullWidth={false}>
          <ConfigDialog />
          <Button variant="ghost" onClick={toggleTheme} aria-label="Toggle theme">
            {theme === 'light' ? <Moon size={18} /> : <Sun size={18} />}
          </Button>
        </Row>
      </Row>

      <Dialog open={isGameOpen} onOpenChange={setIsGameOpen} title="Whac-A-Mole!">
        <WhacAMole key={isGameOpen ? 'open' : 'closed'} />
      </Dialog>

      {projects.length === 0 ? (
        <EmptyState message="No projects found. Create your first project to get started.">
          <CreateProjectDialog onProjectCreated={handleProjectCreated} />
        </EmptyState>
      ) : (
        <Tabs
          items={[allTab, ...projectTabs]}
          value={selectedProjectId}
          onValueChange={handleTabChange}
          headerExtra={<CreateProjectDialog onProjectCreated={handleProjectCreated} />}
        />
      )}
    </Page>
  );
}
