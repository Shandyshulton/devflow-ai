package models

import (
	"strings"
	"time"
)

const (
	BugSeverityCritical = "Critical"
	BugSeverityHigh     = "High"
	BugSeverityMedium   = "Medium"
	BugSeverityLow      = "Low"

	BugStatusOpen       = "Open"
	BugStatusInProgress = "In Progress"
	BugStatusResolved   = "Resolved"
)

// Bug represents a QA defect or user-reported bug record belonging to a Project,
// optionally linked to a Task and an Assignee.
type Bug struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ProjectID        uint      `gorm:"not null;default:1;index" json:"project_id"`
	Project          *Project  `gorm:"foreignKey:ProjectID" json:"project,omitempty"`
	TaskID           *uint     `gorm:"index" json:"task_id"`
	Task             *Task     `gorm:"foreignKey:TaskID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;" json:"task,omitempty"`
	AssigneeID       *uint     `gorm:"index" json:"assignee_id"`
	Assignee         *User     `gorm:"foreignKey:AssigneeID" json:"assignee,omitempty"`
	BugCode          string    `gorm:"size:32;uniqueIndex;not null" json:"bug_code"`
	Title            string    `gorm:"size:200;not null;index" json:"title"`
	Description      string    `gorm:"type:text;not null" json:"description"`
	RelatedFeature   string    `gorm:"size:150;not null" json:"related_feature"`
	StepsToReproduce string    `gorm:"type:text" json:"steps_to_reproduce"`
	ExpectedResult   string    `gorm:"type:text" json:"expected_result"`
	ActualResult     string    `gorm:"type:text" json:"actual_result"`
	Severity         string               `gorm:"size:32;not null;index" json:"severity"`
	Priority         string               `gorm:"size:32;not null;default:'Medium';index" json:"priority"`
	Status           string               `gorm:"size:32;not null;default:'Open';index" json:"status"`
	AIAnalysis       *BugAnalysisResponse `gorm:"serializer:json;type:text" json:"ai_analysis,omitempty"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

// CreateBugRequest is the payload for reporting a new bug.
type CreateBugRequest struct {
	ProjectID        uint   `json:"project_id"`
	TaskID           *uint  `json:"task_id"`
	AssigneeID       *uint  `json:"assignee_id"`
	Title            string `json:"title"`
	Description      string `json:"description"`
	RelatedFeature   string `json:"related_feature"`
	StepsToReproduce string `json:"steps_to_reproduce"`
	ExpectedResult   string `json:"expected_result"`
	ActualResult     string `json:"actual_result"`
	Severity         string `json:"severity"`
	Priority         string `json:"priority"`
	Status           string `json:"status"`
}

// UpdateBugRequest supports full (PUT) and partial (PATCH) updates for an existing bug.
type UpdateBugRequest struct {
	Title            *string      `json:"title"`
	Description      *string      `json:"description"`
	RelatedFeature   *string      `json:"related_feature"`
	TaskID           NullableUint `json:"task_id" swaggertype:"integer"`
	AssigneeID       NullableUint `json:"assignee_id" swaggertype:"integer"`
	StepsToReproduce *string      `json:"steps_to_reproduce"`
	ExpectedResult   *string      `json:"expected_result"`
	ActualResult     *string      `json:"actual_result"`
	Severity         *string      `json:"severity"`
	Priority         *string      `json:"priority"`
	Status           *string      `json:"status"`
}

// NormalizeBugSeverity maps case variants to canonical Bug severity values.
func NormalizeBugSeverity(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case "critical", "crit":
		return BugSeverityCritical, true
	case "high":
		return BugSeverityHigh, true
	case "medium", "med":
		return BugSeverityMedium, true
	case "low":
		return BugSeverityLow, true
	default:
		return "", false
	}
}

// NormalizeBugStatus maps common variants to canonical Bug status values.
func NormalizeBugStatus(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case "open":
		return BugStatusOpen, true
	case "in progress", "in-progress", "in_progress", "inprogress":
		return BugStatusInProgress, true
	case "resolved", "closed", "fixed":
		return BugStatusResolved, true
	default:
		return "", false
	}
}
