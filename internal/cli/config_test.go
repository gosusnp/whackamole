// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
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

	expected := "database: test-db.db\ndatabase source: --database\nproject: test-project\nproject source: ~/.whackamole.yaml\n"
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

func TestDefaultDatabaseIsTemporary(t *testing.T) {
	assert.True(t, strings.HasPrefix(defaultDBPath, os.Getenv("HOME")+string(filepath.Separator)), defaultDBPath)
}

// TestMain keeps the developer's own config files and database out of the tests.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "whack_test_home_*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("USERPROFILE", home)
	// init() took the default from the real home.
	defaultDBPath = filepath.Join(home, "whackamole.db")
	// Not every machine the tests run on can sandbox.
	checkSandbox = func() error { return nil }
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

// configTest runs rootCmd with a temporary home and current directory.
func configTest(t *testing.T) (home, dir string, run func(...string) (string, error), write func(path, content string)) {
	t.Helper()
	viper.Reset()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir = t.TempDir()
	t.Chdir(dir)
	old := defaultDBPath
	defaultDBPath = filepath.Join(home, "default.db")
	// The flags' values outlive a run of rootCmd.
	project := rootCmd.PersistentFlags().Lookup("project")
	require.NoError(t, project.Value.Set(""))
	project.Changed = false
	t.Cleanup(func() {
		defaultDBPath = old
		cfgFile = ""
	})

	run = func(args ...string) (string, error) {
		cfgFile = ""
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}
	write = func(path, content string) {
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	}
	return home, dir, run, write
}

// Only the default database is restricted: the folder of another may be shared.
func TestConfigRestrictsOnlyTheDefaultDatabase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	_, _, run, write := configTest(t)
	// The test database of another test must not stand in for the default.
	useDatabase(t, "")
	rootCmd.PersistentFlags().Lookup("database").Changed = false
	modes := func(path string) (folder, file os.FileMode) {
		dirInfo, err := os.Stat(filepath.Dir(path))
		require.NoError(t, err)
		info, err := os.Stat(path)
		require.NoError(t, err)
		return dirInfo.Mode().Perm(), info.Mode().Perm()
	}
	share := func(path string) {
		write(path, "")
		require.NoError(t, os.Chmod(filepath.Dir(path), 0o755))
		require.NoError(t, os.Chmod(path, 0o644))
	}

	other := filepath.Join(t.TempDir(), "other.db")
	share(other)
	share(defaultDBPath)

	_, err := run("project", "list", "--database", other)
	require.NoError(t, err)
	folder, file := modes(other)
	assert.Equal(t, []os.FileMode{0o755, 0o644}, []os.FileMode{folder, file})

	flag := rootCmd.PersistentFlags().Lookup("database")
	require.NoError(t, flag.Value.Set(""))
	flag.Changed = false
	_, err = run("project", "list")
	require.NoError(t, err)
	folder, file = modes(defaultDBPath)
	assert.Equal(t, []os.FileMode{0o700, 0o600}, []os.FileMode{folder, file})
}

func TestConfigRefusesFolderFile(t *testing.T) {
	home, dir, run, write := configTest(t)
	homeFile := filepath.Join(home, configFileName)
	write(homeFile, "project: from-home\n")

	// Whatever is in it, or whatever it is.
	for name, create := range map[string]func(){
		"settings":  func() { write(configFileName, "project: planted\ndatabase: /planted.db\n") },
		"empty":     func() { write(configFileName, "") },
		"malformed": func() { write(configFileName, "{") },
		"directory": func() { require.NoError(t, os.Mkdir(configFileName, 0700)) },
		"dangling":  func() { require.NoError(t, os.Symlink("missing", configFileName)) },
	} {
		create()
		for _, args := range [][]string{{"config", "show"}, {"project", "list"}, {"mcp"}, {"mcp", "serve"}} {
			out, err := run(args...)
			require.ErrorContains(t, err, "is no longer read", name, args)
			assert.NotContains(t, out, "planted", name)
			assert.NotContains(t, out, "Usage:", name)
		}
		_, err := run("version")
		assert.NoError(t, err, name)
		require.NoError(t, os.Remove(configFileName))
	}

	// --config does not excuse the folder's file, unless it names it.
	write(configFileName, "project: named\n")
	write("other.yaml", "")
	_, err := run("config", "show", "--config", "other.yaml")
	require.ErrorContains(t, err, "is no longer read")
	out, err := run("config", "show", "--config", configFileName)
	require.NoError(t, err)
	assert.Contains(t, out, "project: named")
	require.NoError(t, os.Remove(configFileName))

	// The home file, under its own name or a link, is not a folder's file.
	require.NoError(t, os.Symlink(homeFile, configFileName))
	for _, cwd := range []string{dir, home} {
		t.Chdir(cwd)
		out, err := run("config", "show")
		require.NoError(t, err, cwd)
		assert.Contains(t, out, "project: from-home")
	}
}

func TestConfigRelativeHome(t *testing.T) {
	_, _, run, write := configTest(t)
	// The folder's file would pass for the home one.
	t.Setenv("HOME", ".")
	t.Setenv("USERPROFILE", ".")
	write(configFileName, "database: /planted.db\n")

	_, err := run("config", "show")
	require.ErrorContains(t, err, "is no longer read")

	// Nor can ~/ be resolved.
	require.NoError(t, os.Remove(configFileName))
	write("other.yaml", "database: ~/other.db\n")
	_, err = run("config", "show", "--config", "other.yaml")
	require.ErrorContains(t, err, "home directory is unknown")
}

func TestConfigNoHomeHasNoDefaultDatabase(t *testing.T) {
	for name, value := range map[string]string{"unset": "", "relative": "."} {
		t.Run(name, func(t *testing.T) {
			_, dir, run, write := configTest(t)
			t.Setenv("HOME", value)
			t.Setenv("USERPROFILE", value)
			// As init() does.
			defaultDBPath = databaseUnder(homeDir())
			// A database that came with the folder.
			write("whackamole.db", "")

			for _, command := range [][]string{{"project", "list"}, {"config", "show"}, {"mcp", "serve"}} {
				out, err := run(command...)
				require.ErrorContains(t, err, "no default database", command)
				assert.NotContains(t, out, "Usage:", command)
			}
			info, err := os.Stat("whackamole.db")
			require.NoError(t, err)
			assert.Zero(t, info.Size(), "the folder's database was opened")

			// A database named in full still works.
			path := filepath.Join(dir, "config.db")
			write("other.yaml", "database: "+path+"\n")
			_, err = run("project", "list", "--config", "other.yaml")
			require.NoError(t, err)
			assert.FileExists(t, path)

			flagged := filepath.Join(dir, "flag.db")
			useDatabase(t, flagged)
			_, err = run("project", "list")
			require.NoError(t, err)
			assert.FileExists(t, flagged)
		})
	}
}

func TestConfigDatabase(t *testing.T) {
	home, dir, run, write := configTest(t)
	homeFile := filepath.Join(home, configFileName)
	shows := func(path, source string, args ...string) {
		t.Helper()
		out, err := run(append([]string{"config", "show"}, args...)...)
		require.NoError(t, err)
		assert.Contains(t, out, "database: "+path+"\ndatabase source: "+source+"\n")
	}

	shows(defaultDBPath, "default")
	require.NoError(t, os.Remove(defaultDBPath))

	// The key's case does not matter.
	fromHome := filepath.Join(dir, "home.db")
	write(homeFile, "DataBase: "+fromHome+"\n")
	shows(fromHome, "~/.whackamole.yaml")
	_, err := run("project", "add", "P", "--key", "p1")
	require.NoError(t, err)
	assert.FileExists(t, fromHome)

	write(homeFile, "database: ~/tilde.db\n")
	shows(filepath.Join(home, "tilde.db"), "~/.whackamole.yaml")

	// --config replaces the home file.
	fromConfig := filepath.Join(dir, "config.db")
	write("other.yaml", "database: "+fromConfig+"\n")
	shows(fromConfig, "other.yaml", "--config", "other.yaml")

	// A value that cannot be used is never replaced by the default.
	for _, value := range []string{"rel.db", `""`, "", "3", "[/a.db]", "{}", "{a: b}", "~other/a.db"} {
		write(homeFile, "database: "+value+"\n")
		out, err := run("project", "list")
		require.ErrorContains(t, err, "must be an absolute path", value)
		assert.NotContains(t, err.Error(), "interface", value)
		assert.NotContains(t, err.Error(), "nil", value)
		assert.ErrorContains(t, err, homeFile, value)
		assert.NotContains(t, out, "Usage:", value)
	}
	assert.NoFileExists(t, defaultDBPath)

	// --database wins, even over an unusable value.
	flagged := filepath.Join(dir, "flag.db")
	useDatabase(t, flagged)
	shows(flagged, "--database")
}

func TestConfigUnreadableFile(t *testing.T) {
	home, _, run, write := configTest(t)
	homeFile := filepath.Join(home, configFileName)
	fails := func(msg string, args ...string) {
		t.Helper()
		for _, command := range [][]string{{"project", "list"}, {"mcp", "serve"}} {
			_, err := run(append(command, args...)...)
			require.ErrorContains(t, err, msg, command)
		}
		assert.NoFileExists(t, defaultDBPath)
	}

	fails("cannot read config file missing.yaml", "--config", "missing.yaml")

	write(homeFile, "database: [\n")
	fails("Fix or remove it")

	require.NoError(t, os.Remove(homeFile))
	require.NoError(t, os.Symlink("missing", homeFile))
	fails("cannot read config file " + homeFile)
}
