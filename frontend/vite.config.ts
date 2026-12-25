/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { defineConfig } from 'vite'
import preact from '@preact/preset-vite'
import tailwindcss from '@tailwindcss/vite'

// Port of the `whack ui` that the dev server proxies to.
const apiPort = Number(process.env.WHACK_UI_PORT || 8080)

// https://vite.dev/config/
export default defineConfig({
  plugins: [preact(), tailwindcss()],
  resolve: {
    alias: {
      'react': 'preact/compat',
      'react-dom': 'preact/compat',
      'react/jsx-runtime': 'preact/jsx-runtime',
    },
  },
  server: {
    // The UI is same-origin; CORS would let other localhost pages read the API.
    cors: false,
    proxy: {
      // changeOrigin stays false: `whack ui` compares Origin with Host.
      '/api': { target: `http://127.0.0.1:${apiPort}`, changeOrigin: false },
    },
  },
  build: {
    outDir: '../internal/cli/static',
    emptyOutDir: true,
  },
})
