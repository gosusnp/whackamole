// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"net/http"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
)

type sandboxResponse struct {
	types.Sandbox
	// Warnings are entries that weaken the sandbox.
	Warnings []string `json:"warnings"`
	// Invalid are stored entries that are not used.
	Invalid []types.InvalidEntry `json:"invalid"`
	// Unavailable says why checkers cannot be sandboxed on this machine.
	Unavailable string `json:"unavailable,omitempty"`
}

// registerSandboxHandlers serves the sandbox of a project's checkers. Like the
// rest of the UI, it has no authentication.
func registerSandboxHandlers(mux *http.ServeMux, projects *db.ProjectStore, store *db.SandboxStore, dbPath string) {
	project := requestProject(projects)

	answer := func(w http.ResponseWriter, status int, p *types.Project) {
		entries, invalid, err := store.List(p.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		response := sandboxResponse{
			Sandbox:  types.Sandbox{Enabled: p.CheckerSandbox, RepoSettings: p.CheckerRepoSettings, SandboxEntries: entries},
			Warnings: append([]string{}, db.SandboxWarnings(entries, dbPath)...),
			Invalid:  invalid,
		}
		if err := checkSandbox(); err != nil {
			response.Unavailable = err.Error()
		}
		writeJSON(w, status, response)
	}

	mux.HandleFunc("GET /api/projects/{id}/sandbox", func(w http.ResponseWriter, r *http.Request) {
		if p, ok := project(w, r); ok {
			answer(w, http.StatusOK, p)
		}
	})

	mux.HandleFunc("PUT /api/projects/{id}/sandbox", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var body struct {
			Enabled      *bool `json:"enabled"`
			RepoSettings *bool `json:"repoSettings"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		// One at a time, so that a failure cannot leave half a change.
		if (body.Enabled == nil) == (body.RepoSettings == nil) {
			http.Error(w, "one of enabled and repoSettings is required", http.StatusBadRequest)
			return
		}
		var err error
		if body.Enabled != nil {
			p, err = projects.SetCheckerSandbox(p.ID, *body.Enabled)
		} else {
			p, err = projects.SetCheckerRepoSettings(p.ID, *body.RepoSettings)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		answer(w, http.StatusOK, p)
	})

	mux.HandleFunc("POST /api/projects/{id}/sandbox/entries", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var body types.SandboxEntries
		if !decodeJSON(w, r, &body) {
			return
		}
		if _, err := store.Add(p.ID, body); err != nil {
			writeError(w, err)
			return
		}
		answer(w, http.StatusCreated, p)
	})

	mux.HandleFunc("DELETE /api/projects/{id}/sandbox/entries", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var entries types.SandboxEntries
		q := r.URL.Query()
		for _, d := range q["write"] {
			entries.WriteDirs = append(entries.WriteDirs, types.DirectoryPath(d))
		}
		entries.Hosts = q["host"]
		for _, name := range q["env"] {
			entries.Env = append(entries.Env, types.EnvVar{Name: name})
		}
		if err := store.Remove(p.ID, entries); err != nil {
			writeError(w, err)
			return
		}
		answer(w, http.StatusOK, p)
	})
}
