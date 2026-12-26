/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useEffect, useRef, useState } from 'preact/hooks';
import { memo } from 'preact/compat';
import { useDeletion, DELETION_DURATION } from '../contexts/DeletionContext';

interface DeletionProgressBarProps {
  taskId: number;
  startTime: number;
  className?: string;
  position?: 'top' | 'bottom';
}

export const DeletionProgressBar = memo(function DeletionProgressBar({
  taskId,
  startTime,
  className,
  position = 'bottom',
}: DeletionProgressBarProps) {
  const { getDeletion, subscribe } = useDeletion();
  const getDeletionRef = useRef(getDeletion);
  getDeletionRef.current = getDeletion;

  const [progress, setProgress] = useState(() => {
    const elapsed = Date.now() - startTime;
    return Math.max(0, 1 - elapsed / DELETION_DURATION);
  });

  useEffect(() => {
    return subscribe((now) => {
      const isStillPending = !!getDeletionRef.current(taskId);
      if (!isStillPending) {
        return;
      }

      const elapsed = now - startTime;
      const nextProgress = Math.max(0, 1 - elapsed / DELETION_DURATION);
      setProgress(nextProgress);
    });
  }, [startTime, taskId, subscribe]);

  const colorClass = progress > 0.3 ? 'deletion-bar-safe' : 'deletion-bar-urgent';
  const positionClass = position === 'top' ? 'deletion-bar-top' : '';

  return (
    <div
      role="progressbar"
      aria-live="assertive"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(progress * 100)}
      className={`deletion-bar ${colorClass} ${positionClass} ${className || ''}`}
      style={{ transform: `scaleX(${progress})` }}
    />
  );
});
