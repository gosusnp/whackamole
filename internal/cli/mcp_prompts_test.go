// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrewPrompt(t *testing.T) {
	for _, role := range []types.Role{types.RoleCoder, types.RoleReviewer, types.RoleUX, types.RoleSecurity, types.RoleArchitect, types.RolePrompt} {
		rules, err := crewPrompt(role)
		require.NoError(t, err)
		assert.Contains(t, rules, "## Crew rules")
		assert.Contains(t, rules, "## Your role: "+string(role))
		assert.Equal(t, 1, strings.Count(rules, "## Your role: "))
		assert.Equal(t, role != types.RoleCoder, strings.Contains(rules, "## Checkers"))
	}

	_, err := crewPrompt("refactoring")
	assert.Error(t, err)
}

func TestServerInstructions(t *testing.T) {
	identified := callerSession{id: "session-1"}
	assert.Contains(t, instructionsPrompt, "register_session")

	assert.Equal(t, instructionsPrompt, serverInstructions(identified, ""))
	assert.Equal(t, instructionsPrompt+"\nBe helpful", serverInstructions(identified, "Be helpful"))
	assert.Equal(t, "Be helpful", serverInstructions(callerSession{}, "Be helpful"))
	assert.Empty(t, serverInstructions(callerSession{}, ""))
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
