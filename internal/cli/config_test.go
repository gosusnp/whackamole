// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigCmd(t *testing.T) {
	// Reset viper for this test
	viper.Reset()
	t.Chdir(t.TempDir())
	useDatabase(t, "test-db.db")
	viper.Set("project", "test-project")

	b := bytes.NewBufferString("")
	rootCmd.SetOut(b)
	rootCmd.SetArgs([]string{"config", "show"})

	err := rootCmd.Execute()
	assert.NoError(t, err)

	expected := "database: test-db.db\nproject: test-project\nproject source: ~/.whackamole.yaml\n"
	assert.Equal(t, expected, b.String())
}

func TestConfigRefusesUnknownSubcommand(t *testing.T) {
	viper.Reset()
	t.Chdir(t.TempDir())
	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetErr(&bytes.Buffer{})
	rootCmd.SetArgs([]string{"config", "set-local", "project", "p1"})

	assert.ErrorContains(t, rootCmd.Execute(), `unknown command "set-local"`)
	assert.NoFileExists(t, ".whackamole.yaml")
}

func TestConfigGlobalCmd(t *testing.T) {
	// Create a temporary database for the test
	tmpFile, err := os.CreateTemp("", "whack_config_cli_test_*.db")
	assert.NoError(t, err)
	dbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(dbPath)

	// Set the database path in viper
	viper.Reset()
	useDatabase(t, dbPath)

	// Test config set
	b := bytes.NewBufferString("")
	rootCmd.SetOut(b)
	rootCmd.SetArgs([]string{"config", "set", "mcp_instructions", "Be helpful"})
	err = rootCmd.Execute()
	assert.NoError(t, err)
	assert.Contains(t, b.String(), "Config 'mcp_instructions' set successfully.")

	// Test config list
	b.Reset()
	rootCmd.SetArgs([]string{"config", "list"})
	err = rootCmd.Execute()
	assert.NoError(t, err)
	assert.Contains(t, b.String(), "mcp_instructions: Be helpful")
}

func TestConfigWriteLocalMDsCmd(t *testing.T) {
	// Create a temporary database for the test
	tmpFile, err := os.CreateTemp("", "whack_config_write_md_test_*.db")
	assert.NoError(t, err)
	dbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(dbPath)

	// Set the database path in viper
	viper.Reset()
	useDatabase(t, dbPath)
	viper.Set("project", "test-proj")

	// Set the template in global config
	b := bytes.NewBufferString("")
	rootCmd.SetOut(b)
	rootCmd.SetArgs([]string{"config", "set", "local_md_template", "Project is $PROJECT_KEY"})
	err = rootCmd.Execute()
	assert.NoError(t, err)

	// Run write-local-mds
	b.Reset()
	rootCmd.SetArgs([]string{"config", "write-local-mds"})
	err = rootCmd.Execute()
	assert.NoError(t, err)
	assert.Contains(t, b.String(), "Updated CLAUDE.local.md")
	assert.Contains(t, b.String(), "Updated GEMINI.local.md")

	// Clean up generated files
	defer os.Remove("CLAUDE.local.md")
	defer os.Remove("GEMINI.local.md")

	// Verify file contents
	for _, filename := range []string{"CLAUDE.local.md", "GEMINI.local.md"} {
		data, err := os.ReadFile(filename)
		assert.NoError(t, err)
		content := string(data)
		assert.Contains(t, content, "<!-- whackAmole-start -->")
		assert.Contains(t, content, "Project is test-proj")
		assert.Contains(t, content, "<!-- whackAmole-end -->")
	}

	// Test recovery from corrupted markers (start only)
	err = os.WriteFile("CLAUDE.local.md", []byte("Existing content\n<!-- whackAmole-start -->\nOld content\n"), 0644)
	assert.NoError(t, err)

	rootCmd.SetArgs([]string{"config", "write-local-mds"})
	err = rootCmd.Execute()
	assert.NoError(t, err)

	data, err := os.ReadFile("CLAUDE.local.md")
	assert.NoError(t, err)
	content := string(data)
	assert.Contains(t, content, "Existing content")
	assert.Contains(t, content, "<!-- whackAmole-start -->")
	assert.Contains(t, content, "Project is test-proj")
	assert.Contains(t, content, "<!-- whackAmole-end -->")
	// Verify it didn't duplicate the start marker or append at the very end incorrectly
	assert.Equal(t, 1, strings.Count(content, "<!-- whackAmole-start -->"))
}

func TestConfigIgnoresUnprefixedEnvVars(t *testing.T) {
	viper.Reset()
	t.Setenv("DATABASE", "from-env.db")
	t.Setenv("PROJECT", "from-env")

	b := bytes.NewBufferString("")
	rootCmd.SetOut(b)
	rootCmd.SetArgs([]string{"config", "show"})

	assert.NoError(t, rootCmd.Execute())
	assert.NotContains(t, b.String(), "from-env")
}

// TestMain keeps the developer's own config files out of the tests.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "whack_test_home_*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("USERPROFILE", home)
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// useDatabase runs rootCmd against path, as --database does, until the test ends.
func useDatabase(t *testing.T, path string) {
	t.Helper()
	flag := rootCmd.PersistentFlags().Lookup("database")
	old, changed := flag.Value.String(), flag.Changed
	require.NoError(t, rootCmd.PersistentFlags().Set("database", path))
	t.Cleanup(func() {
		_ = flag.Value.Set(old)
		flag.Changed = changed
	})
}

func TestConfigFiles(t *testing.T) {
	viper.Reset()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := t.TempDir()
	t.Chdir(dir)
	homeFile := filepath.Join(home, ".whackamole.yaml")

	run := func(args ...string) (string, error) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}
	write := func(path, content string) {
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	}

	useDatabase(t, filepath.Join(dir, "whack.db"))

	// Only the home file sets the default. The folder's is refused, and its value
	// is not shown.
	write(homeFile, "project: from-home\n")
	write(".whackamole.yaml", "project: from-folder\n")
	for _, args := range [][]string{{"config", "show"}, {"project", "list"}, {"task", "list", "-p", "p1"}} {
		out, err := run(args...)
		require.ErrorContains(t, err, ".whackamole.yaml sets project", args)
		assert.NotContains(t, out, "from-folder")
		assert.NotContains(t, out, "Usage:")
	}
	_, err := run("version")
	assert.NoError(t, err)

	// The flag's value outlives a run of rootCmd.
	project := rootCmd.PersistentFlags().Lookup("project")
	require.NoError(t, project.Value.Set(""))
	project.Changed = false

	// The MCP server does not use the file, so it still runs.
	assert.NoError(t, checkConfig(mcpCmd, nil))
	assert.NoError(t, checkConfig(mcpServeCmd, nil))

	// In the home directory the two are one file.
	t.Chdir(home)
	out, err := run("config", "show")
	require.NoError(t, err)
	assert.Contains(t, out, "project: from-home")
	t.Chdir(dir)

	// Neither file may choose the database, however the key is written.
	planted := filepath.Join(dir, "planted.db")
	for _, path := range []string{".whackamole.yaml", homeFile} {
		write(homeFile, "")
		write(".whackamole.yaml", "")
		write(path, "DataBase: "+planted+"\n")

		for _, args := range [][]string{{"project", "list"}, {"mcp"}, {"config", "show"}} {
			out, err = run(args...)
			require.ErrorContains(t, err, "sets database", args)
			assert.ErrorContains(t, err, filepath.Base(path))
			assert.NotContains(t, out, "planted.db")
			assert.NotContains(t, out, "Usage:")
		}
		assert.NoFileExists(t, planted)

		_, err = run("version")
		assert.NoError(t, err)
	}

	// Both files are named at once.
	write(homeFile, "database: a.db\n")
	write(".whackamole.yaml", "database: b.db\n")
	_, err = run("project", "list")
	require.ErrorContains(t, err, homeFile+" and ")

	// Nor may a --config file.
	write(homeFile, "")
	write(".whackamole.yaml", "")
	write("other.yaml", "database: "+planted+"\n")
	// The flag's value outlives a run of rootCmd.
	t.Cleanup(func() { cfgFile = "" })
	_, err = run("project", "list", "--config", "other.yaml")
	require.ErrorContains(t, err, "other.yaml sets database")
	assert.NoFileExists(t, planted)
	cfgFile = ""
}
