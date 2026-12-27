// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUIAPI(t *testing.T) {
	// Setup temp DB
	tmpFile, err := os.CreateTemp("", "whack_ui_test_*.db")
	require.NoError(t, err)
	testDbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(testDbPath)

	database, err := db.Open(testDbPath)
	require.NoError(t, err)
	defer database.Close()

	handler, err := newUIServer(database, 8080, nil)
	require.NoError(t, err)

	server := httptest.NewServer(handler)
	defer server.Close()

	t.Run("ConfigInitial", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/api/configs")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var configs []types.GlobalConfig
		err = json.NewDecoder(resp.Body).Decode(&configs)
		require.NoError(t, err)
		assert.Len(t, configs, 1)
		assert.Equal(t, types.ConfigKeyLocalMDTemplate, configs[0].Key)
	})

	t.Run("StaticFiles", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")

		resp, err = http.Get(server.URL + "/favicon.png")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "image/png")
	})

	t.Run("CreateProject", func(t *testing.T) {
		p := types.Project{Name: "API Project", Key: "api-p"}
		body, _ := json.Marshal(p)
		resp, err := http.Post(server.URL+"/api/projects", "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var created types.Project
		err = json.NewDecoder(resp.Body).Decode(&created)
		require.NoError(t, err)
		assert.Equal(t, "API Project", created.Name)
		assert.Equal(t, types.ProjectKey("api-p"), created.Key)
	})

	t.Run("ListProjects", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/api/projects")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var projects []types.Project
		err = json.NewDecoder(resp.Body).Decode(&projects)
		require.NoError(t, err)
		assert.NotEmpty(t, projects)
		assert.Equal(t, "API Project", projects[0].Name)
	})

	t.Run("GetProject", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/api/projects/1")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var project types.Project
		err = json.NewDecoder(resp.Body).Decode(&project)
		require.NoError(t, err)
		assert.Equal(t, types.ProjectID(1), project.ID)
		assert.Equal(t, "API Project", project.Name)
	})

	t.Run("UpdateProject", func(t *testing.T) {
		p := types.Project{Name: "Updated Project", Key: "api-p-upd"}
		body, _ := json.Marshal(p)
		req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/projects/1", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var updated types.Project
		err = json.NewDecoder(resp.Body).Decode(&updated)
		require.NoError(t, err)
		assert.Equal(t, "Updated Project", updated.Name)
	})

	t.Run("CheckerAutoMode", func(t *testing.T) {
		put := func(path, body string) *http.Response {
			req, err := http.NewRequest(http.MethodPut, server.URL+path, strings.NewReader(body))
			require.NoError(t, err)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			t.Cleanup(func() { _ = resp.Body.Close() })
			return resp
		}
		const path = "/api/projects/1/checker-auto-mode"

		resp := put(path, `{"enabled":true}`)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		var p types.Project
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&p))
		assert.True(t, p.CheckerAutoMode)

		// A project edit cannot change it.
		resp = put("/api/projects/1", `{"name":"Updated Project","key":"api-p-upd","checkerAutoMode":false}`)
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&p))
		assert.True(t, p.CheckerAutoMode)

		assert.Equal(t, http.StatusBadRequest, put(path, `{}`).StatusCode)
		assert.Equal(t, http.StatusNotFound, put("/api/projects/99/checker-auto-mode", `{"enabled":true}`).StatusCode)
	})

	t.Run("CreateTask", func(t *testing.T) {
		tk := types.Task{
			ProjectID: 1,
			Name:      "API Task",
			Type:      types.TaskTypeFeat,
			Status:    types.TaskStatusNotStarted,
		}
		body, _ := json.Marshal(tk)
		resp, err := http.Post(server.URL+"/api/tasks", "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var created types.Task
		err = json.NewDecoder(resp.Body).Decode(&created)
		require.NoError(t, err)
		assert.Equal(t, "API Task", created.Name)
		assert.Equal(t, types.ProjectID(1), created.ProjectID)
	})

	t.Run("GetTask", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/api/tasks/1")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var task types.Task
		err = json.NewDecoder(resp.Body).Decode(&task)
		require.NoError(t, err)
		assert.Equal(t, types.TaskID(1), task.ID)
		assert.Equal(t, "API Task", task.Name)
	})

	t.Run("UpdateTask", func(t *testing.T) {
		tk := types.Task{
			Name:   "Updated Task",
			Type:   types.TaskTypeBug,
			Status: types.TaskStatusInProgress,
		}
		body, _ := json.Marshal(tk)
		req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/tasks/1", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var updated types.Task
		err = json.NewDecoder(resp.Body).Decode(&updated)
		require.NoError(t, err)
		assert.Equal(t, "Updated Task", updated.Name)
		assert.Equal(t, types.TaskStatusInProgress, updated.Status)
	})

	t.Run("ListTasks", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/api/tasks?projectId=1")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var tasks []types.Task
		err = json.NewDecoder(resp.Body).Decode(&tasks)
		require.NoError(t, err)
		assert.NotEmpty(t, tasks)
		assert.Equal(t, "Updated Task", tasks[0].Name)
	})

	t.Run("DeleteTask", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodDelete, server.URL+"/api/tasks/1", nil)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)

		resp, err = http.Get(server.URL + "/api/tasks/1")
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("DeleteProject", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodDelete, server.URL+"/api/projects/1", nil)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)

		resp, err = http.Get(server.URL + "/api/projects/1")
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("DeleteCompletedTasks", func(t *testing.T) {
		// Create a project
		p := types.Project{Name: "Cleanup Project", Key: "clean-p"}
		pBody, _ := json.Marshal(p)
		resp, _ := http.Post(server.URL+"/api/projects", "application/json", bytes.NewBuffer(pBody))
		var createdProject types.Project
		_ = json.NewDecoder(resp.Body).Decode(&createdProject)
		pid := createdProject.ID

		// Create tasks
		tasks := []types.Task{
			{ProjectID: pid, Name: "Active", Status: types.TaskStatusInProgress},
			{ProjectID: pid, Name: "Completed", Status: types.TaskStatusCompleted},
			{ProjectID: pid, Name: "Closed", Status: types.TaskStatusClosed},
		}

		for _, tk := range tasks {
			body, _ := json.Marshal(tk)
			_, _ = http.Post(server.URL+"/api/tasks", "application/json", bytes.NewBuffer(body))
		}

		// Verify initial count
		resp, _ = http.Get(server.URL + "/api/tasks?projectId=" + strconv.FormatInt(int64(pid), 10))
		var initialTasks []types.Task
		_ = json.NewDecoder(resp.Body).Decode(&initialTasks)
		assert.Equal(t, 3, len(initialTasks))

		// Call cleanup
		req, _ := http.NewRequest(http.MethodDelete, server.URL+"/api/tasks/cleanup?projectId="+strconv.FormatInt(int64(pid), 10), nil)
		resp, err = http.DefaultClient.Do(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)

		// Verify only 1 task remains
		resp, _ = http.Get(server.URL + "/api/tasks?projectId=" + strconv.FormatInt(int64(pid), 10))
		var remainingTasks []types.Task
		_ = json.NewDecoder(resp.Body).Decode(&remainingTasks)
		assert.Equal(t, 1, len(remainingTasks))
		assert.Equal(t, "Active", remainingTasks[0].Name)
	})

	t.Run("ConfigHandlers", func(t *testing.T) {
		// Update config
		c := types.GlobalConfig{Key: types.ConfigKeyMCPInstructions, Value: "Test Value"}
		body, _ := json.Marshal(c)
		resp, err := http.Post(server.URL+"/api/configs", "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)

		// List configs
		resp, err = http.Get(server.URL + "/api/configs")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var configs []types.GlobalConfig
		err = json.NewDecoder(resp.Body).Decode(&configs)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(configs), 2)

		found := false
		for _, conf := range configs {
			if conf.Key == types.ConfigKeyMCPInstructions {
				assert.Equal(t, "Test Value", conf.Value)
				found = true
			}
		}
		assert.True(t, found, "mcp_instructions should be in the list")
	})

	t.Run("InvalidConfigKey", func(t *testing.T) {
		c := types.GlobalConfig{Key: "malicious_key", Value: "Some Value"}
		body, _ := json.Marshal(c)
		resp, err := http.Post(server.URL+"/api/configs", "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("GetHistory", func(t *testing.T) {
		// Create a project to generate history
		p := types.Project{Name: "History Project", Key: "hist-p"}
		body, _ := json.Marshal(p)
		resp, err := http.Post(server.URL+"/api/projects", "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		// Get history
		resp, err = http.Get(server.URL + "/api/history")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var history []types.History
		err = json.NewDecoder(resp.Body).Decode(&history)
		require.NoError(t, err)
		assert.NotEmpty(t, history)

		// Check if at least one entry is for the project creation
		found := false
		for _, h := range history {
			if h.ObjectType == "project" && h.Operation == "create" {
				found = true
				break
			}
		}
		assert.True(t, found, "History should contain project creation event")
	})

	t.Run("ErrorStatus", func(t *testing.T) {
		send := func(method, path, body string) int {
			req, err := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
			require.NoError(t, err)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			return resp.StatusCode
		}
		project, err := db.NewProjectStore(database, db.NewHistoryStore(database)).Create("Errors", "errs")
		require.NoError(t, err)
		id := strconv.FormatInt(int64(project.ID), 10)
		_, err = db.NewProjectStore(database, db.NewHistoryStore(database)).Create("Taken", "cmds-taken")
		require.NoError(t, err)

		for _, c := range []struct {
			method, path, body string
			status             int
		}{
			{"POST", "/api/projects", `{"name":""}`, http.StatusBadRequest},
			{"POST", "/api/projects", `{"name":"Again","key":"errs"}`, http.StatusConflict},
			{"PUT", "/api/projects/" + id, `{"name":"Errors","key":"cmds-taken"}`, http.StatusConflict},
			{"PUT", "/api/projects/999", `{"name":"x","key":"x"}`, http.StatusNotFound},
			{"GET", "/api/projects/999", "", http.StatusNotFound},
			{"POST", "/api/tasks", `{"projectId":999,"name":"x"}`, http.StatusBadRequest},
			{"POST", "/api/tasks", `{"projectId":` + id + `,"name":"x","type":"nope"}`, http.StatusBadRequest},
			{"PUT", "/api/tasks/999", `{"name":"x","type":"feat","status":"review"}`, http.StatusNotFound},
			{"PATCH", "/api/tasks/999", `{"name":"x"}`, http.StatusNotFound},
			{"PATCH", "/api/tasks/999", `{"nope":"x"}`, http.StatusBadRequest},
			{"GET", "/api/tasks/999", "", http.StatusNotFound},
			{"GET", "/api/tasks?projectId=x", "", http.StatusBadRequest},
			{"GET", "/api/history?afterHistoryId=x", "", http.StatusBadRequest},
		} {
			assert.Equal(t, c.status, send(c.method, c.path, c.body), "%s %s %s", c.method, c.path, c.body)
		}

		// A task with a finding still open cannot be deleted.
		task, err := db.NewTaskStore(database, db.NewHistoryStore(database)).Create(project.ID, "Reviewed", "", "", "")
		require.NoError(t, err)
		_, err = db.NewSessionStore(database, db.NewHistoryStore(database)).Register(task.ID, types.RoleReviewer, "reviewer-session", "")
		require.NoError(t, err)
		_, err = db.NewFindingStore(database, db.NewHistoryStore(database)).Add(task.ID, db.NewFinding{
			Role: types.RoleReviewer, Kind: types.FindingKindNit, What: "x", SessionID: "reviewer-session",
		})
		require.NoError(t, err)
		assert.Equal(t, http.StatusConflict, send("DELETE", "/api/tasks/"+strconv.FormatInt(int64(task.ID), 10), ""))

		// Findings are read-only, and a missing task is not a server error.
		assert.Equal(t, http.StatusNotFound, send("GET", "/api/tasks/999/findings", ""))
		assert.Equal(t, http.StatusBadRequest, send("GET", "/api/findings", ""))
		for _, path := range []string{"/api/findings?projectId=" + id, "/api/tasks/" + strconv.FormatInt(int64(task.ID), 10) + "/findings"} {
			assert.Equal(t, http.StatusOK, send("GET", path, ""), path)
			assert.NotEqual(t, http.StatusOK, send("POST", path, "{}"), path)
		}

		// A task without findings has an empty list, not null.
		list := func(taskID types.TaskID) string {
			resp, err := http.Get(server.URL + "/api/tasks/" + strconv.FormatInt(int64(taskID), 10) + "/findings")
			require.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			return strings.TrimSpace(string(body))
		}
		bare, err := db.NewTaskStore(database, db.NewHistoryStore(database)).Create(project.ID, "Bare", "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "[]", list(bare.ID))

		// What waits on the user comes first.
		findingStore := db.NewFindingStore(database, db.NewHistoryStore(database))
		asked, err := findingStore.Add(task.ID, db.NewFinding{
			Role: types.RoleReviewer, Kind: types.FindingKindQuestion, What: "y", SessionID: "reviewer-session",
		})
		require.NoError(t, err)
		_, err = findingStore.Update(task.ID, asked.ID, db.FindingUpdate{
			Role: types.RoleReviewer, UserQuestion: "Which?", SessionID: "reviewer-session",
		})
		require.NoError(t, err)
		var findings []types.Finding
		require.NoError(t, json.Unmarshal([]byte(list(task.ID)), &findings))
		require.Len(t, findings, 2)
		assert.Equal(t, asked.ID, findings[0].ID)
	})

	t.Run("Sessions", func(t *testing.T) {
		history := db.NewHistoryStore(database)
		p, err := db.NewProjectStore(database, history).Create("Sessions", "sess")
		require.NoError(t, err)
		task, err := db.NewTaskStore(database, history).Create(p.ID, "Crewed", "", "", "")
		require.NoError(t, err)

		get := func() string {
			resp, err := http.Get(server.URL + "/api/sessions?projectId=" + strconv.FormatInt(int64(p.ID), 10))
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, http.StatusOK, resp.StatusCode)
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			return strings.TrimSpace(string(body))
		}
		assert.Equal(t, "[]", get())

		_, err = db.NewSessionStore(database, history).Register(task.ID, types.RoleCoder, "coder-session", "/repo")
		require.NoError(t, err)
		// The UI, unlike MCP results, gives the session ID.
		assert.Contains(t, get(), `"sessionId":"coder-session"`)
	})

	t.Run("ProjectDirectories", func(t *testing.T) {
		history := db.NewHistoryStore(database)
		p, err := db.NewProjectStore(database, history).Create("Directories", "dirs")
		require.NoError(t, err)
		url := server.URL + "/api/projects/" + strconv.FormatInt(int64(p.ID), 10) + "/directories"
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)

		post := func(path string) int {
			body, err := json.Marshal(map[string]string{"path": path})
			require.NoError(t, err)
			resp, err := http.Post(url, "application/json", bytes.NewBuffer(body))
			require.NoError(t, err)
			return resp.StatusCode
		}
		assert.Equal(t, http.StatusCreated, post(dir))
		assert.Equal(t, http.StatusConflict, post(dir))
		// A relative path would resolve against the server's own directory.
		assert.Equal(t, http.StatusBadRequest, post("."))

		resp, err := http.Get(url)
		require.NoError(t, err)
		var paths []string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&paths))
		assert.Equal(t, []string{dir}, paths)

		remove := func() int {
			req, err := http.NewRequest(http.MethodDelete, url+"?path="+neturl.QueryEscape(dir), nil)
			require.NoError(t, err)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			return resp.StatusCode
		}
		assert.Equal(t, http.StatusNoContent, remove())
		assert.Equal(t, http.StatusNotFound, remove())

		// A directory another project lists is added, with a warning.
		other, err := db.NewProjectStore(database, history).Create("Twin", "twin")
		require.NoError(t, err)
		_, err = db.NewDirectoryStore(database).Add(other.ID, dir)
		require.NoError(t, err)
		body, err := json.Marshal(map[string]string{"path": dir})
		require.NoError(t, err)
		added, err := http.Post(url, "application/json", bytes.NewBuffer(body))
		require.NoError(t, err)
		var result map[string]string
		require.NoError(t, json.NewDecoder(added.Body).Decode(&result))
		assert.Contains(t, result["warning"], "Also listed by twin")
	})

	t.Run("ProjectCommands", func(t *testing.T) {
		history := db.NewHistoryStore(database)
		p, err := db.NewProjectStore(database, history).Create("Commands", "cmds")
		require.NoError(t, err)
		url := server.URL + "/api/projects/" + strconv.FormatInt(int64(p.ID), 10) + "/commands"

		post := func(body string) *http.Response {
			resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
			require.NoError(t, err)
			return resp
		}
		assert.Equal(t, http.StatusCreated, post(`{"command":"go test ./...","description":"Tests","roles":[]}`).StatusCode)
		assert.Equal(t, http.StatusBadRequest, post(`{"command":"a && b","description":"x"}`).StatusCode)
		assert.Equal(t, http.StatusConflict, post(`{"command":"go test ./...","description":"Again"}`).StatusCode)

		resp, err := http.Get(url)
		require.NoError(t, err)
		var commands []types.ProjectCommand
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&commands))
		require.Len(t, commands, 1)
		assert.Equal(t, types.CommandLine("go test ./..."), commands[0].Command)

		put := func(command, next string) int {
			req, err := http.NewRequest(http.MethodPut, url+"?command="+command, bytes.NewBufferString(`{"command":"`+next+`","description":"All tests","roles":["reviewer"]}`))
			require.NoError(t, err)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			return resp.StatusCode
		}
		assert.Equal(t, http.StatusOK, put("go+test+.%2F...", "go test ./..."))
		assert.Equal(t, http.StatusNotFound, put("nope", "nope"))

		remove := func() int {
			req, err := http.NewRequest(http.MethodDelete, url+"?command=go+test+.%2F...", nil)
			require.NoError(t, err)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			return resp.StatusCode
		}
		assert.Equal(t, http.StatusNoContent, remove())
		assert.Equal(t, http.StatusNotFound, remove())

		resp, err = http.Get(server.URL + "/api/projects/999/commands")
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
