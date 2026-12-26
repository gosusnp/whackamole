// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// claudeSettingsPath returns the user settings file of Claude Code.
func claudeSettingsPath() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Abs(filepath.Join(dir, "settings.json"))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find the Claude Code settings: %w", err)
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// denyEdit is a settings file with a deny rule added, not yet written.
type denyEdit struct {
	target string // the file behind any symlink
	data   []byte // nil if the file already has the rule
	mode   fs.FileMode
}

// planDenyRule reads the settings file at path and adds rule to
// permissions.deny, keeping every other value. It writes nothing. Its errors do
// not quote the file, which may hold secrets.
func planDenyRule(path, rule string) (denyEdit, error) {
	edit := denyEdit{target: path, mode: 0o600}

	// Renaming over a symlink would replace it with a regular file.
	link, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return edit, err
	case link.Mode()&fs.ModeSymlink != 0:
		if edit.target, err = filepath.EvalSymlinks(path); err != nil {
			return edit, err
		}
	}

	settings := map[string]json.RawMessage{}
	data, err := os.ReadFile(edit.target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return edit, err
	default:
		info, err := os.Stat(edit.target)
		if err != nil {
			return edit, err
		}
		edit.mode = info.Mode().Perm()

		dec := json.NewDecoder(bytes.NewReader(data))
		if err := dec.Decode(&settings); err != nil {
			return edit, fmt.Errorf("not a JSON object: %w", err)
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) || settings == nil {
			return edit, errors.New("not a single JSON object")
		}
	}

	permissions := map[string]json.RawMessage{}
	if raw, found := settings["permissions"]; found {
		if err := json.Unmarshal(raw, &permissions); err != nil || permissions == nil {
			return edit, errors.New(`"permissions" is not an object`)
		}
	}
	var deny []json.RawMessage
	if raw, found := permissions["deny"]; found {
		if err := json.Unmarshal(raw, &deny); err != nil || deny == nil {
			return edit, errors.New(`"permissions.deny" is not an array`)
		}
	}
	for _, raw := range deny {
		var existing string
		if json.Unmarshal(raw, &existing) == nil && existing == rule {
			return edit, nil
		}
	}

	added, err := marshalUnescaped(rule)
	if err != nil {
		return edit, err
	}
	if permissions["deny"], err = marshalUnescaped(append(deny, added)); err != nil {
		return edit, err
	}
	if settings["permissions"], err = marshalUnescaped(permissions); err != nil {
		return edit, err
	}
	edit.data, err = marshalUnescaped(settings)
	return edit, err
}

// marshalUnescaped is json.Marshal, indented and leaving <, > and & as they
// are. Every level needs it: marshaling a RawMessage escapes it again.
func marshalUnescaped(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return out.Bytes(), err
}

// write replaces the settings file in one step.
func (e denyEdit) write() error {
	dir := filepath.Dir(e.target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	_, err = tmp.Write(e.data)
	if err := errors.Join(err, tmp.Chmod(e.mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), e.target)
}
