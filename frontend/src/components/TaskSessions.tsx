/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Badge } from './ui/Badge';
import { CopyableValue } from './ui/CopyableValue';
import { Text } from './ui/Text';
import type { Session } from '../types';

interface TaskSessionsProps {
  /** In the order to show them. */
  sessions: Session[];
  /** The last refresh failed, so the list can be out of date. */
  failed: boolean;
}

const date = (value: string) => (
  <time dateTime={value}>
    {new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}
  </time>
);

// Names, folders and IDs are not Markdown: they are shown as plain text.
export function TaskSessions({ sessions, failed }: TaskSessionsProps) {
  return (
    <div>
      {failed && (
        <Text muted small>
          Couldn't refresh sessions.
        </Text>
      )}
      <ul className="session-list">
        {sessions.map((s) => (
          <li key={s.role} className="session">
            <div className="session-head">
              <Badge>{s.role}</Badge>
              <span className="session-name">{s.sessionName}</span>
            </div>
            <CopyableValue value={s.sessionId} label="Copy session ID" />
            {s.cwd && (
              <div>
                Folder: <span className="session-folder">{s.cwd}</span>
              </div>
            )}
            {/* Not "active": the session may have stopped. */}
            <div>Holds the role since {date(s.createdAt)}</div>
          </li>
        ))}
      </ul>
    </div>
  );
}
