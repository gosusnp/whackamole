// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FindingID identifies a finding within a task, such as B1 or N3.
type FindingID string

// Parse splits an ID into its kind and sequence number.
func (id FindingID) Parse() (FindingKind, int, error) {
	s := strings.ToUpper(strings.TrimSpace(string(id)))
	if len(s) >= 2 {
		for kind, prefix := range findingPrefixes {
			if s[:1] != prefix {
				continue
			}
			if seq, err := strconv.Atoi(s[1:]); err == nil && seq > 0 {
				return kind, seq, nil
			}
		}
	}
	return "", 0, fmt.Errorf("invalid finding id: %q", id)
}

type FindingKind string

const (
	FindingKindBlocker    FindingKind = "blocker"
	FindingKindSuggestion FindingKind = "suggestion"
	FindingKindNit        FindingKind = "nit"
	FindingKindQuestion   FindingKind = "question"
)

var findingPrefixes = map[FindingKind]string{
	FindingKindBlocker:    "B",
	FindingKindSuggestion: "S",
	FindingKindNit:        "N",
	FindingKindQuestion:   "Q",
}

// ID returns the finding ID for the given sequence number of this kind.
func (k FindingKind) ID(seq int) FindingID {
	return FindingID(findingPrefixes[k] + strconv.Itoa(seq))
}

func ParseFindingKind(s string) (FindingKind, error) {
	kind := FindingKind(strings.ToLower(strings.TrimSpace(s)))
	if _, ok := findingPrefixes[kind]; !ok {
		return "", fmt.Errorf("invalid finding kind: %q (blocker, suggestion, nit, question)", s)
	}
	return kind, nil
}

type Role string

const (
	RoleCoder     Role = "coder"
	RoleDoctor    Role = "doctor" // finds what the checkers' sandbox needs
	RoleReviewer  Role = "reviewer"
	RoleUX        Role = "ux"        // user experience: advises and checks
	RoleSecurity  Role = "security"  // advises and checks
	RoleArchitect Role = "architect" // design and structure: advises and checks
	RolePrompt    Role = "prompt"    // text that agents read: advises and checks
)

var (
	// CheckerRoles review the coder's work: they may add findings, and the coder
	// may start them. A new role is not one unless it is listed here.
	CheckerRoles = []Role{RoleReviewer, RoleUX, RoleSecurity, RoleArchitect, RolePrompt}
	// LeadRoles work with the user and may start checkers. A task has one of them
	// only, and no session holds both.
	LeadRoles = []Role{RoleCoder, RoleDoctor}
	// Roles is every role.
	Roles = slices.Concat(LeadRoles, CheckerRoles)
	// CrewRoles are those that work on a change: project commands and findings
	// are theirs. A doctor has neither.
	CrewRoles = append([]Role{RoleCoder}, CheckerRoles...)
)

// JoinRoles lists roles for a message.
func JoinRoles(roles []Role) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = string(role)
	}
	return strings.Join(names, ", ")
}

func ParseRole(s string) (Role, error) {
	role := Role(strings.ToLower(strings.TrimSpace(s)))
	if !slices.Contains(Roles, role) {
		return "", fmt.Errorf("invalid role: %q (%s)", s, JoinRoles(Roles))
	}
	return role, nil
}

type FindingState string

const (
	FindingStateOpen     FindingState = "open"
	FindingStateFixed    FindingState = "fixed"
	FindingStateDeclined FindingState = "declined"
	FindingStateClosed   FindingState = "closed"
)

func ParseFindingState(s string) (FindingState, error) {
	switch state := FindingState(strings.ToLower(strings.TrimSpace(s))); state {
	case FindingStateOpen, FindingStateFixed, FindingStateDeclined, FindingStateClosed:
		return state, nil
	default:
		return "", fmt.Errorf("invalid finding state: %q (open, fixed, declined, closed)", s)
	}
}

type FindingResolution string

const (
	FindingResolutionFixed     FindingResolution = "fixed"
	FindingResolutionDeclined  FindingResolution = "declined"
	FindingResolutionWithdrawn FindingResolution = "withdrawn"
)

type Finding struct {
	ID           FindingID         `json:"id"`
	TaskID       TaskID            `json:"taskId"`
	Kind         FindingKind       `json:"kind"`
	Owner        Role              `json:"owner"`
	Assignee     Role              `json:"assignee"` // fixes or declines it
	FromUser     bool              `json:"fromUser"`
	Location     string            `json:"where"`
	What         string            `json:"what"`
	State        FindingState      `json:"state"`
	Resolution   FindingResolution `json:"resolution,omitempty"`
	OwnerNote    string            `json:"ownerNote,omitempty"`
	AssigneeNote string            `json:"assigneeNote,omitempty"`
	UserQuestion string            `json:"userQuestion,omitempty"`
	UserAnswer   string            `json:"userAnswer,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// NeedsUser reports whether a question to the user is waiting for an answer.
func (f Finding) NeedsUser() bool {
	return f.UserQuestion != "" && f.UserAnswer == ""
}

// Rank orders findings for the user: waiting on them, not closed, closed.
func (f Finding) Rank() int {
	switch {
	case f.NeedsUser():
		return 0
	case f.State != FindingStateClosed:
		return 1
	default:
		return 2
	}
}

// SortForUser sorts findings by rank, keeping the order within one.
func SortForUser(findings []Finding) {
	slices.SortStableFunc(findings, func(a, b Finding) int { return a.Rank() - b.Rank() })
}

// FindingSummary counts the findings of a task.
type FindingSummary struct {
	TaskID    TaskID `json:"taskId"`
	NotClosed int    `json:"notClosed"`
	NeedsUser int    `json:"needsUser"`
}
