/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { defineConfig, mergeConfig } from 'vitest/config';
import viteConfig from './vite.config';

export default mergeConfig(viteConfig, defineConfig({
  test: {
    environment: 'jsdom',
    // From Node 25, Node's own localStorage hides jsdom's. Older Node rejects unknown flags.
    execArgv: ['--no-experimental-webstorage'].filter((flag) =>
      process.allowedNodeEnvironmentFlags.has(flag),
    ),
    // Lets the react -> preact/compat alias reach into these.
    server: { deps: { inline: [/@radix-ui/, /react-markdown/] } },
    setupFiles: ['./src/test-setup.ts'],
  },
}));
