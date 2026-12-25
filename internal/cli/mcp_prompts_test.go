// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrewPrompt(t *testing.T) {
	for _, role := range []types.Role{types.RoleCoder, types.RoleReviewer} {
		rules, err := crewPrompt(role)
		require.NoError(t, err)
		assert.Contains(t, rules, "## Crew rules")
		assert.Contains(t, rules, "## Your role: "+string(role))
	}

	_, err := crewPrompt("security")
	assert.Error(t, err)
}
