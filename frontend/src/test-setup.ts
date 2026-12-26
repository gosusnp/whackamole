/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import '@testing-library/jest-dom/vitest';
import { afterEach, afterAll } from 'vitest';
import { cleanup } from '@testing-library/preact';
import { vi } from 'vitest';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) =>
  setTimeout(() => cb(Date.now()), 16),
);
vi.stubGlobal('cancelAnimationFrame', (id: number | undefined) => {
  if (id !== undefined) {
    clearTimeout(id);
  }
});

vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);

Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: vi.fn().mockImplementation((query) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: vi.fn(), // deprecated
    removeListener: vi.fn(), // deprecated
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })),
});

// Preact may still have a frame timer pending when a test file ends. Let it fire
// before jsdom is torn down, or it fails on a missing cancelAnimationFrame.
afterAll(() => new Promise((resolve) => setTimeout(resolve, 50)));
