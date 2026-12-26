// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

import "time"

// SessionID identifies an agent's session, such as a Claude Code session.
type SessionID string

// Session is the agent session holding a role on a task.
type Session struct {
	TaskID      TaskID    `json:"taskId"`
	Role        Role      `json:"role"`
	SessionID   SessionID `json:"-"`           // kept from agents: with it, one could act under the role
	SessionName string    `json:"sessionName"` // address used to message it
	Cwd         string    `json:"cwd"`         // folder to resume from
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// UISession is a Session as the web UI shows it. It carries the session ID, so
// it must never be part of an MCP result.
type UISession struct {
	TaskID      TaskID    `json:"taskId"`
	Role        Role      `json:"role"`
	SessionID   SessionID `json:"sessionId"`
	SessionName string    `json:"sessionName"`
	Cwd         string    `json:"cwd,omitempty"`
	CreatedAt   time.Time `json:"createdAt"` // when the role was registered
}
