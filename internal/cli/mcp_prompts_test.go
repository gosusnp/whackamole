// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrewPrompt(t *testing.T) {
	for _, role := range types.Roles {
		rules, err := crewPrompt(role, false)
		require.NoError(t, err)
		assert.Contains(t, rules, "## Crew rules")
		assert.Contains(t, rules, "## Your role: "+string(role))
		assert.Equal(t, 1, strings.Count(rules, "## Your role: "))
		assert.Equal(t, slices.Contains(types.CheckerRoles, role), strings.Contains(rules, "## Checkers"))
		assert.Equal(t, slices.Contains(types.CheckerRoles, role), strings.Contains(rules, "## Checker limits"))
	}

	// A doctor's checker does not review, but must not stop on prompts either.
	for _, role := range types.CheckerRoles {
		rules, err := crewPrompt(role, true)
		require.NoError(t, err)
		assert.Contains(t, rules, "## Checker limits")
		assert.NotContains(t, rules, "## Checkers")
	}

	for _, role := range []types.Role{"refactoring", "base", "checker", "limits", "brief", "instructions", "project"} {
		_, err := crewPrompt(role, false)
		assert.Error(t, err, role)
	}
}

func TestServerInstructions(t *testing.T) {
	identified := callerSession{id: "session-1"}
	assert.Contains(t, instructionsPrompt, "register_session")

	assert.Equal(t, instructionsPrompt, serverInstructions(identified, "", ""))
	assert.Equal(t, instructionsPrompt+"\nThe project\nBe helpful",
		serverInstructions(identified, "The project", "Be helpful"))
	// An unidentified session still needs the project.
	assert.Equal(t, "The project\nBe helpful", serverInstructions(callerSession{}, "The project", "Be helpful"))
	assert.Empty(t, serverInstructions(callerSession{}, "", ""))
}

func TestProjectPrompt(t *testing.T) {
	line, err := projectPrompt(nil)
	require.NoError(t, err)
	assert.Empty(t, line)

	line, err = projectPrompt([]types.ProjectKey{"app"})
	require.NoError(t, err)
	assert.Contains(t, line, "project key for this directory is `app`")

	line, err = projectPrompt([]types.ProjectKey{"api", "web"})
	require.NoError(t, err)
	assert.Contains(t, line, "several whack projects: `api`, `web`.")
}

func TestMCPServerSendsInstructions(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "session-1")
	path := filepath.Join(t.TempDir(), "whack.db")
	database, err := db.Open(path)
	require.NoError(t, err)
	defer database.Close()
	err = db.NewConfigStore(database).UpdateConfig(types.ConfigKeyMCPInstructions, "Be helpful")
	require.NoError(t, err)

	s, err := createMCPServer(path)
	require.NoError(t, err)
	response := s.HandleMessage(context.Background(), json.RawMessage(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))

	out, err := json.Marshal(response)
	require.NoError(t, err)
	var initialized struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(out, &initialized))
	assert.Equal(t, instructionsPrompt+"\nBe helpful", initialized.Result.Instructions)
}

func TestMCPServerNamesProject(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	path := filepath.Join(t.TempDir(), "whack.db")
	database, err := db.Open(path)
	require.NoError(t, err)
	defer database.Close()
	project, err := db.NewProjectStore(database, db.NewHistoryStore(database)).Create("App", "app")
	require.NoError(t, err)
	dir := t.TempDir()
	_, err = db.NewDirectoryStore(database).Add(project.ID, dir)
	require.NoError(t, err)
	t.Chdir(dir)

	s, err := createMCPServer(path)
	require.NoError(t, err)
	response := s.HandleMessage(context.Background(), json.RawMessage(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))

	out, err := json.Marshal(response)
	require.NoError(t, err)
	assert.Contains(t, string(out), "project key for this directory is `app`")
	assert.NotContains(t, string(out), dir)
}

func TestMCPServerOffersDoctorPrompt(t *testing.T) {
	s, err := createMCPServer(filepath.Join(t.TempDir(), "whack.db"))
	require.NoError(t, err)
	response := s.HandleMessage(context.Background(), json.RawMessage(
		`{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"doctor"}}`))

	out, err := json.Marshal(response)
	require.NoError(t, err)
	var got struct {
		Result struct {
			Messages []struct {
				Role    string `json:"role"`
				Content struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(out, &got))
	require.Len(t, got.Result.Messages, 1)
	assert.Equal(t, "user", got.Result.Messages[0].Role)
	assert.Equal(t, requestDoctorPrompt, got.Result.Messages[0].Content.Text)
}
