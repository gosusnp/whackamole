// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintable(t *testing.T) {
	tests := []struct {
		name, in, line, text string
	}{
		{"plain", "café 日本", "café 日本", "café 日本"},
		{"joiners are kept", "👩\u200d💻 \u200c", "👩\u200d💻 \u200c", "👩\u200d💻 \u200c"},
		{"escape sequence", "a\x1b]52;c;x\x07", `a\x1b]52;c;x\a`, `a\x1b]52;c;x\a`},
		{"C1 and DEL", "\u009b\x7f", `\u009b\x7f`, `\u009b\x7f`},
		{"lone bytes", "\x9b\xff", `\x9b\xff`, `\x9b\xff`},
		{"bidi override", "a\u202eb\u2066", `a\u202eb\u2066`, `a\u202eb\u2066`},
		{"line breaks and tabs", "a\nb\tc", `a\nb\tc`, "a\nb\tc"},
		{"CRLF and lone CR", "a\r\nb\rc", `a\r\nb\rc`, "a\nb" + `\rc`},
		{"line separator", "a\u2028b", `a\u2028b`, "a\u2028b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.line, printableLine(tt.in))
			assert.Equal(t, tt.text, printableText(tt.in))
		})
	}
}

// A description must not be able to add lines that read as the command's own.
func TestTaskShowEscapesStoredText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(path)
	require.NoError(t, err)
	history := db.NewHistoryStore(database)
	project, err := db.NewProjectStore(database, history).Create("Test", "test")
	require.NoError(t, err)
	task, err := db.NewTaskStore(database, history).Create(project.ID, "task", "", "", "")
	require.NoError(t, err)
	// Written past the store, which would escape it, as an older row is.
	_, err = database.Exec("UPDATE tasks SET name = ?, description = ? WHERE id = ?",
		"a\nb\x1b[2J", "text\nStatus: completed", task.ID)
	require.NoError(t, err)
	require.NoError(t, database.Close())

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	useDatabase(t, path)
	rootCmd.SetArgs([]string{"task", "show", fmt.Sprint(task.ID)})
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetArgs(nil)
	})
	require.NoError(t, rootCmd.Execute())

	assert.Contains(t, out.String(), `a\nb\x1b[2J`)
	assert.Contains(t, out.String(), "\n    Status: completed")
	assert.NotContains(t, out.String(), "\x1b")
}
