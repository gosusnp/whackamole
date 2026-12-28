// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

//go:embed static
var staticFS embed.FS

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start the web UI",
	Long: `Start the embedded web user interface to manage tasks and projects visually.

The UI has no authentication. It listens on this machine only and answers to
localhost, 127.0.0.1, ::1 and any name given with --allow-host. Whoever can reach
an allowed name, for example through a reverse proxy, has full access, including
adding commands that agents run without a permission prompt, turning on auto
mode for checkers and turning off their sandbox.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		port, _ := cmd.Flags().GetInt("port")
		values, _ := cmd.Flags().GetStringArray("allow-host")
		allowedHosts, err := parseAllowedHosts(values)
		if err != nil {
			return err
		}
		dbPath := getDBPath(cmd)

		database, err := db.Open(dbPath)
		if err != nil {
			return err
		}
		defer database.Close()

		handler, err := newUIServer(database, dbPath, port, allowedHosts)
		if err != nil {
			return err
		}

		listeners, err := listenLoopback(port)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Starting UI on http://localhost:%d\n", port)
		return serve(listeners, handler)
	},
}

func newUIServer(database *sql.DB, dbPath string, port int, allowedHosts []string) (http.Handler, error) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	historyStore := db.NewHistoryStore(database)
	projectStore := db.NewProjectStore(database, historyStore)
	taskStore := db.NewTaskStore(database, historyStore)
	configStore := db.NewConfigStore(database)

	registerProjectHandlers(mux, projectStore)
	registerCheckerModeHandler(mux, projectStore)
	registerTaskHandlers(mux, taskStore)
	registerConfigHandlers(mux, configStore)
	registerHistoryHandlers(mux, historyStore)
	registerFindingHandlers(mux, db.NewFindingStore(database, historyStore))
	registerCommandHandlers(mux, projectStore, db.NewCommandStore(database))
	registerDirectoryHandlers(mux, projectStore, db.NewDirectoryStore(database))
	registerSandboxHandlers(mux, projectStore, db.NewSandboxStore(database), dbPath)
	registerSessionHandlers(mux, db.NewSessionStore(database, historyStore))

	mux.Handle("/", http.FileServer(http.FS(sub)))

	return secureUIHandler(mux, port, allowedHosts), nil
}

// writeJSON answers with value. A failure to send it is not reported: the status
// is already sent.
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeError answers with the status that fits the kind of a store error.
func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, db.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, db.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, db.ErrConflict):
		status = http.StatusConflict
	}
	http.Error(w, err.Error(), status)
}

// maxBodyMiB limits a request body, far above what the UI sends.
const maxBodyMiB = 10

// decodeJSON reads the request body into value, or answers why it cannot.
func decodeJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	body := http.MaxBytesReader(w, r.Body, maxBodyMiB<<20)
	if err := json.NewDecoder(body).Decode(value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			msg := fmt.Sprintf("request body is too large (limit %d MiB)", maxBodyMiB)
			http.Error(w, msg, http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// parseID reads an ID sent by the client, or answers that name is invalid.
func parseID[T ~int64](w http.ResponseWriter, value, name string) (T, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		http.Error(w, "invalid "+name, http.StatusBadRequest)
		return 0, false
	}
	return T(id), true
}

// queryProjectID reads the required projectId query parameter.
func queryProjectID(w http.ResponseWriter, r *http.Request) (types.ProjectID, bool) {
	value := r.URL.Query().Get("projectId")
	if value == "" {
		http.Error(w, "projectId query parameter is required", http.StatusBadRequest)
		return 0, false
	}
	return parseID[types.ProjectID](w, value, "projectId")
}

func registerHistoryHandlers(mux *http.ServeMux, store *db.HistoryStore) {
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		var after types.HistoryID
		if value := r.URL.Query().Get("afterHistoryId"); value != "" {
			var ok bool
			if after, ok = parseID[types.HistoryID](w, value, "afterHistoryId"); !ok {
				return
			}
		}
		updates, err := store.GetUpdates(after)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updates)
	})
}

// registerFindingHandlers serves findings read-only: the UI has no
// authentication, so it cannot tell the user's answer from an agent's.
func registerFindingHandlers(mux *http.ServeMux, store *db.FindingStore) {
	mux.HandleFunc("GET /api/findings", func(w http.ResponseWriter, r *http.Request) {
		projectID, ok := queryProjectID(w, r)
		if !ok {
			return
		}
		summaries, err := store.Summaries(projectID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, summaries)
	})

	mux.HandleFunc("GET /api/tasks/{id}/findings", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.TaskID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		findings, err := store.List(id, db.FindingFilter{})
		if err != nil {
			writeError(w, err)
			return
		}
		types.SortForUser(findings)
		if findings == nil {
			findings = []types.Finding{}
		}
		writeJSON(w, http.StatusOK, findings)
	})
}

// registerSessionHandlers serves the sessions of a project's tasks, with the
// session IDs that MCP results leave out.
func registerSessionHandlers(mux *http.ServeMux, store *db.SessionStore) {
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		projectID, ok := queryProjectID(w, r)
		if !ok {
			return
		}
		sessions, err := store.ListByProject(projectID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sessions)
	})
}

func registerProjectHandlers(mux *http.ServeMux, store *db.ProjectStore) {
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		projects, err := store.List()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, projects)
	})

	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		var p types.Project
		if !decodeJSON(w, r, &p) {
			return
		}
		project, err := store.Create(p.Name, p.Key)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, project)
	})

	mux.HandleFunc("GET /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.ProjectID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		project, err := store.Get(id)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, project)
	})

	mux.HandleFunc("PUT /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.ProjectID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		var p types.Project
		if !decodeJSON(w, r, &p) {
			return
		}
		project, err := store.Update(id, p.Name, p.Key)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, project)
	})

	mux.HandleFunc("DELETE /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.ProjectID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		if err := store.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// registerCheckerModeHandler sets the permission mode of a project's checkers.
// Like the rest of the UI, it has no authentication.
func registerCheckerModeHandler(mux *http.ServeMux, store *db.ProjectStore) {
	mux.HandleFunc("PUT /api/projects/{id}/checker-auto-mode", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.ProjectID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Enabled == nil {
			http.Error(w, "enabled is required", http.StatusBadRequest)
			return
		}
		p, err := store.SetCheckerAutoMode(id, *body.Enabled)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
	})
}

// requestProject returns a function that returns the project of a request, or
// answers why there is none.
func requestProject(projects *db.ProjectStore) func(http.ResponseWriter, *http.Request) (*types.Project, bool) {
	return func(w http.ResponseWriter, r *http.Request) (*types.Project, bool) {
		id, ok := parseID[types.ProjectID](w, r.PathValue("id"), "id")
		if !ok {
			return nil, false
		}
		p, err := projects.Get(id)
		if err != nil {
			writeError(w, err)
			return nil, false
		}
		return p, true
	}
}

// registerDirectoryHandlers serves the directories where a project's commands
// and auto mode apply. Like the rest of the UI, it has no authentication.
func registerDirectoryHandlers(mux *http.ServeMux, projects *db.ProjectStore, store *db.DirectoryStore) {
	project := requestProject(projects)

	mux.HandleFunc("GET /api/projects/{id}/directories", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		paths, err := store.List(p.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, paths)
	})

	mux.HandleFunc("POST /api/projects/{id}/directories", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		added, err := store.Add(p.ID, body.Path)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, struct {
			Path    types.DirectoryPath `json:"path"`
			Warning string              `json:"warning,omitempty"`
		}{added, tieWarning(store, p.Key, added)})
	})

	mux.HandleFunc("DELETE /api/projects/{id}/directories", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		if _, err := store.Remove(p.ID, r.URL.Query().Get("path")); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// registerCommandHandlers serves the commands of a project, which checkers run
// without a permission prompt. Like the rest of the UI, it has no authentication.
func registerCommandHandlers(mux *http.ServeMux, projects *db.ProjectStore, store *db.CommandStore) {
	project := requestProject(projects)

	mux.HandleFunc("GET /api/projects/{id}/commands", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		commands, err := store.List(p.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, commands)
	})

	mux.HandleFunc("POST /api/projects/{id}/commands", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var c types.ProjectCommand
		if !decodeJSON(w, r, &c) {
			return
		}
		c.ProjectID = p.ID
		added, err := store.Add(c)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, added)
	})

	// The command is in the query, as it may hold slashes.
	mux.HandleFunc("PUT /api/projects/{id}/commands", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		var c types.ProjectCommand
		if !decodeJSON(w, r, &c) {
			return
		}
		c.ProjectID = p.ID
		updated, err := store.Update(types.CommandLine(r.URL.Query().Get("command")), c)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})

	mux.HandleFunc("DELETE /api/projects/{id}/commands", func(w http.ResponseWriter, r *http.Request) {
		p, ok := project(w, r)
		if !ok {
			return
		}
		if err := store.Remove(p.ID, types.CommandLine(r.URL.Query().Get("command"))); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func registerTaskHandlers(mux *http.ServeMux, store *db.TaskStore) {
	mux.HandleFunc("GET /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		projectID, ok := queryProjectID(w, r)
		if !ok {
			return
		}
		tasks, err := store.ListByProject(projectID, true)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, tasks)
	})

	mux.HandleFunc("POST /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		var t types.Task
		if !decodeJSON(w, r, &t) {
			return
		}
		task, err := store.Create(t.ProjectID, t.Name, t.Description, t.Type, t.Status)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, task)
	})

	mux.HandleFunc("GET /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.TaskID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		task, err := store.Get(id)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("PUT /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.TaskID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		var t types.Task
		if !decodeJSON(w, r, &t) {
			return
		}
		task, err := store.Update(id, t.Name, t.Description, t.Type, t.Status)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("PATCH /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.TaskID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		var updates map[string]interface{}
		if !decodeJSON(w, r, &updates) {
			return
		}
		task, err := store.Patch(id, updates)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("DELETE /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID[types.TaskID](w, r.PathValue("id"), "id")
		if !ok {
			return
		}
		if err := store.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("DELETE /api/tasks/cleanup", func(w http.ResponseWriter, r *http.Request) {
		projectID, ok := queryProjectID(w, r)
		if !ok {
			return
		}
		if err := store.DeleteCompleted(projectID); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func registerConfigHandlers(mux *http.ServeMux, store *db.ConfigStore) {
	mux.HandleFunc("GET /api/configs", func(w http.ResponseWriter, r *http.Request) {
		configs, err := store.GetConfigs()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, configs)
	})

	mux.HandleFunc("POST /api/configs", func(w http.ResponseWriter, r *http.Request) {
		var c types.GlobalConfig
		if !decodeJSON(w, r, &c) {
			return
		}
		if err := store.UpdateConfig(c.Key, c.Value); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func init() {
	rootCmd.AddCommand(uiCmd)
	uiCmd.Flags().IntP("port", "P", 8080, "Port to run the UI on")
	uiCmd.Flags().StringArray("allow-host", nil, "Also answer to this host name, e.g. for a reverse proxy (repeatable); still listens on this machine only. Whoever reaches it has full access, including allowing directories, adding commands agents run unprompted and turning on auto mode for checkers")
}
