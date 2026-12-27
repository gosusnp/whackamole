// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectFromDirectory(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	useDatabase(t, filepath.Join(t.TempDir(), "whack.db"))
	flag := rootCmd.PersistentFlags().Lookup("project")
	reset := func() {
		_ = flag.Value.Set("")
		flag.Changed = false
	}
	t.Cleanup(reset)

	run := func(args ...string) (string, error) {
		reset()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}
	must := func(args ...string) string {
		out, err := run(args...)
		require.NoError(t, err, args)
		return out
	}
	for _, key := range []string{"outer", "inner", "twin"} {
		must("project", "add", key, "-k", key)
	}

	root := t.TempDir()
	nested := filepath.Join(root, "nested", "deeper")
	require.NoError(t, os.MkdirAll(nested, 0700))
	outside := t.TempDir()
	must("project", "dir", "add", "outer", root)
	must("project", "dir", "add", "inner", filepath.Dir(nested))
	viper.Set("project", "twin")

	// The nearest listed directory wins, over the default too.
	t.Chdir(nested)
	assert.Contains(t, must("config", "show"), "project: inner\n")
	t.Chdir(root)
	assert.Contains(t, must("config", "show"), "project: outer\n")
	assert.Contains(t, must("config", "show", "-p", "twin"), "project source: --project")

	// A symlink leading out of a listed directory is not in it.
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(outside, link))
	t.Chdir(link)
	assert.Contains(t, must("config", "show"), "project source: ~/.whackamole.yaml")

	// A tie is an error, and never falls back to the default.
	assert.Contains(t, must("project", "dir", "add", "twin", root), "Also listed by outer")
	t.Chdir(root)
	_, err := run("task", "clear-finished")
	require.ErrorContains(t, err, "(outer, twin): pass -p <key>")
}
