/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { LocationProvider, Router, Route } from 'preact-iso';
import { ProjectDashboard } from './pages/ProjectDashboard';
import { DesignElements } from './pages/DesignElements';
import { DeletionProvider } from './contexts/DeletionContext';

export function App() {
  return (
    <LocationProvider>
      <DeletionProvider>
        <main>
          <Router>
            <Route path="/" component={ProjectDashboard} />
            {/* Not &&: Router's types reject false. */}
            {import.meta.env.DEV
              ? [<Route path="/design-elements" component={DesignElements} />]
              : []}
            <Route default component={ProjectDashboard} />
          </Router>
        </main>
      </DeletionProvider>
    </LocationProvider>
  );
}
