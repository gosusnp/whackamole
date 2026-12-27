// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStoredForms(t *testing.T) {
	tests := []struct {
		name, in, line, text string
	}{
		{"plain", "héllo", "héllo", "héllo"},
		{"escape sequence", "a\x1b[31mb", `a\x1b[31mb`, `a\x1b[31mb`},
		{"line breaks and tabs", "a\r\n\tb\u2028c", "a b c", "a\n\tb\u2028c"},
		{"lone carriage return", "a\rb", "a b", `a\rb`},
		{"trailing newline", "a\n", "a", "a\n"},
		{"C1 control", "a\u009bb", `a\u009bb`, `a\u009bb`},
		{"invalid byte", "a\x9bb", `a\x9bb`, `a\x9bb`},
		{"bidi override and isolate", "\u202e\u2067", `\u202e\u2067`, `\u202e\u2067`},
		{"bidi marks and joiners", "\u200e\u200f\u061c\u200d", "\u200e\u200f\u061c\u200d", "\u200e\u200f\u061c\u200d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.line, storedLine(tt.in))
			assert.Equal(t, tt.text, storedText(tt.in))
			assert.Equal(t, tt.line, storedLine(tt.line), "saving again changes nothing")
			assert.Equal(t, tt.text, storedText(tt.text), "saving again changes nothing")
		})
	}
}

// Every write of free text escapes it.
func TestStoresEscapeOnSave(t *testing.T) {
	database, err := Open(t.TempDir() + "/test.db")
	require.NoError(t, err)
	defer database.Close()
	history := NewHistoryStore(database)

	const (
		dirty = "a\x1b\nb\n"
		line  = `a\x1b b`
		text  = `a\x1b` + "\nb\n"
		// Finding values and names are trimmed.
		trimmed = `a\x1b` + "\nb"
	)

	projects := NewProjectStore(database, history)
	p, err := projects.Create(dirty, "")
	require.NoError(t, err)
	assert.Equal(t, line, p.Name)
	assert.Equal(t, types.ProjectKey("a-b"), p.Key, "the key is not made from the escapes")
	p, err = projects.Update(p.ID, dirty, p.Key)
	require.NoError(t, err)
	assert.Equal(t, line, p.Name)

	tasks := NewTaskStore(database, history)
	task, err := tasks.Create(p.ID, dirty, dirty, "", "")
	require.NoError(t, err)
	assert.Equal(t, line, task.Name)
	assert.Equal(t, text, task.Description)
	task, err = tasks.Update(task.ID, dirty, dirty, task.Type, task.Status)
	require.NoError(t, err)
	assert.Equal(t, line, task.Name)
	assert.Equal(t, text, task.Description)
	task, err = tasks.Patch(task.ID, map[string]any{"name": dirty, "description": dirty})
	require.NoError(t, err)
	assert.Equal(t, line, task.Name)
	assert.Equal(t, text, task.Description)

	sessions := NewSessionStore(database, history)
	_, err = sessions.Register(task.ID, types.RoleReviewer, "r", "/")
	require.NoError(t, err)
	_, err = sessions.Register(task.ID, types.RoleCoder, "c", "/")
	require.NoError(t, err)

	findings := NewFindingStore(database, history)
	f, err := findings.Add(task.ID, NewFinding{
		Role: types.RoleReviewer, Kind: types.FindingKindNit,
		Location: dirty, What: dirty, SessionID: "r",
	})
	require.NoError(t, err)
	assert.Equal(t, line, f.Location)
	assert.Equal(t, trimmed, f.What)
	f, err = findings.Update(task.ID, f.ID, FindingUpdate{
		Role: types.RoleReviewer, Note: dirty, UserQuestion: dirty, SessionID: "r",
	})
	require.NoError(t, err)
	assert.Equal(t, trimmed, f.OwnerNote)
	assert.Equal(t, trimmed, f.UserQuestion)
	f, err = findings.Update(task.ID, f.ID, FindingUpdate{Role: types.RoleReviewer, UserAnswer: dirty, SessionID: "r"})
	require.NoError(t, err)
	assert.Equal(t, trimmed, f.UserAnswer)
	f, err = findings.Update(task.ID, f.ID, FindingUpdate{Role: types.RoleCoder, Note: dirty, SessionID: "c"})
	require.NoError(t, err)
	assert.Equal(t, trimmed, f.AssigneeNote)

	configs := NewConfigStore(database)
	require.NoError(t, configs.UpdateConfig(types.ConfigKeyMCPInstructions, dirty))
	c, err := configs.GetConfig(types.ConfigKeyMCPInstructions)
	require.NoError(t, err)
	assert.Equal(t, text, c.Value)
}

// A name of only line breaks is empty, not a name.
func TestBlankNamesAreRefused(t *testing.T) {
	database, err := Open(t.TempDir() + "/test.db")
	require.NoError(t, err)
	defer database.Close()
	history := NewHistoryStore(database)

	_, err = NewProjectStore(database, history).Create("\r\n\u2028", "key")
	assert.ErrorIs(t, err, ErrInvalid)
	_, err = NewTaskStore(database, history).Create(1, "\n\u2029", "", "", "")
	assert.ErrorIs(t, err, ErrInvalid)
}
