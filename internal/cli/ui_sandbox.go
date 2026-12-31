// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"errors"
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
	// DockerSocketUnavailable says why checkers cannot get the Docker socket.
	DockerSocketUnavailable string `json:"dockerSocketUnavailable,omitempty"`
	// DockerSocketUnsupported is set where that can never change.
	DockerSocketUnsupported bool `json:"dockerSocketUnsupported,omitempty"`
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
			Sandbox: types.Sandbox{Enabled: p.CheckerSandbox, RepoSettings: p.CheckerRepoSettings,
				DockerSocket: p.CheckerDockerSocket, SandboxEntries: entries},
			Warnings: append([]string{}, db.SandboxWarnings(entries, dbPath)...),
			Invalid:  invalid,
		}
		if err := checkSandbox(); err != nil {
			response.Unavailable = err.Error()
		}
		if _, err := findDockerSocket(); err != nil {
			response.DockerSocketUnavailable = err.Error()
			response.DockerSocketUnsupported = errors.Is(err, errNotMacOS)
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
			DockerSocket *bool `json:"dockerSocket"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		// One at a time, so that a failure cannot leave half a change.
		given := 0
		for _, v := range []*bool{body.Enabled, body.RepoSettings, body.DockerSocket} {
			if v != nil {
				given++
			}
		}
		if given != 1 {
			http.Error(w, "one of enabled, repoSettings and dockerSocket is required", http.StatusBadRequest)
			return
		}
		var err error
		switch {
		case body.Enabled != nil:
			p, err = projects.SetCheckerSandbox(p.ID, *body.Enabled)
		case body.RepoSettings != nil:
			p, err = projects.SetCheckerRepoSettings(p.ID, *body.RepoSettings)
		default:
			p, err = projects.SetCheckerDockerSocket(p.ID, *body.DockerSocket)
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
		for _, path := range q["read"] {
			entries.ReadPaths = append(entries.ReadPaths, types.ReadPath(path))
		}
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
