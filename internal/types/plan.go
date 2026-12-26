// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

import (
	"fmt"
	"strings"
)

type StepStatus string

const (
	StepStatusTodo  StepStatus = "todo"
	StepStatusDoing StepStatus = "doing"
	StepStatusDone  StepStatus = "done"
)

func ParseStepStatus(s string) (StepStatus, error) {
	switch status := StepStatus(strings.ToLower(strings.TrimSpace(s))); status {
	case StepStatusTodo, StepStatusDoing, StepStatusDone:
		return status, nil
	default:
		return "", fmt.Errorf("invalid step status: %q (todo, doing, done)", s)
	}
}

// Step is a high-level step of a task's plan.
type Step struct {
	Number int        `json:"number"` // names it within its task; numbers can have gaps
	Title  string     `json:"title"`
	Status StepStatus `json:"status"`
}

// ReviewStatus says how far a role's review is. Empty means none is planned.
type ReviewStatus string

const (
	ReviewExpected ReviewStatus = "expected"
	ReviewAsked    ReviewStatus = "asked"
	ReviewDone     ReviewStatus = "done" // as reported by the reviewer itself
)

// TaskAgent is what a task's plan records about a checking role.
type TaskAgent struct {
	Role   Role         `json:"role"`
	Topic  string       `json:"topic,omitempty"` // of the last consultation
	Review ReviewStatus `json:"review,omitempty"`
}

// Purpose is why the coder brings a role in.
type Purpose string

const (
	PurposeAdvice Purpose = "advice"
	PurposeReview Purpose = "review"
)

func ParsePurpose(s string) (Purpose, error) {
	switch p := Purpose(strings.ToLower(strings.TrimSpace(s))); p {
	case PurposeAdvice, PurposeReview:
		return p, nil
	default:
		return "", fmt.Errorf("invalid purpose: %q (advice, review)", s)
	}
}
