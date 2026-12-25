// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"strings"
	"testing"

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
