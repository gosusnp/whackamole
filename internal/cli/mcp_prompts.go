// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	_ "embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/gosusnp/whackamole/internal/types"
)

// The crew prompts. Each rule belongs in one of them only.
var (
	//go:embed prompts/base.md
	basePrompt string
	//go:embed prompts/coder.md
	coderPrompt string
	//go:embed prompts/reviewer.md
	reviewerPrompt string
	//go:embed prompts/brief.md
	briefText string

	briefTemplate = template.Must(template.New("brief").Parse(briefText))
)

// briefData fills the first prompt of a session that whack starts.
type briefData struct {
	Role      types.Role
	TaskID    types.TaskID
	CoderName string
}

// crewPrompt returns the rules for a session holding role.
func crewPrompt(role types.Role) (string, error) {
	switch role {
	case types.RoleCoder:
		return basePrompt + "\n" + coderPrompt, nil
	case types.RoleReviewer:
		return basePrompt + "\n" + reviewerPrompt, nil
	}
	return "", fmt.Errorf("no prompt for role %q", role)
}

func briefPrompt(data briefData) (string, error) {
	var b strings.Builder
	if err := briefTemplate.Execute(&b, data); err != nil {
		return "", fmt.Errorf("failed to write the brief: %w", err)
	}
	return b.String(), nil
}
