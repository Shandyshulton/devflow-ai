package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	TaskStatusToDo       = "To Do"
	TaskStatusInProgress = "In Progress"
	TaskStatusDone       = "Done"

	PriorityHigh   = "High"
	PriorityMedium = "Medium"
	PriorityLow    = "Low"
)

// Task represents a software development work item belonging to a Project.
type Task struct {
	ID          uint          `gorm:"primaryKey" json:"id"`
	ProjectID   uint          `gorm:"not null;default:1;index" json:"project_id"`
	Project     *Project      `gorm:"foreignKey:ProjectID" json:"project,omitempty"`
	AssigneeID  *uint         `gorm:"index" json:"assignee_id"`
	Assignee    *User         `gorm:"foreignKey:AssigneeID" json:"assignee,omitempty"`
	Title       string        `gorm:"size:200;not null" json:"title"`
	Description string        `gorm:"type:text" json:"description"`
	Status      string        `gorm:"size:32;not null;default:'To Do';index" json:"status"`
	Priority    string        `gorm:"size:32;not null;default:'Medium';index" json:"priority"`
	DueDate     *time.Time    `gorm:"index" json:"due_date"`
	Subtasks    []TaskSubtask `gorm:"foreignKey:TaskID;constraint:OnDelete:CASCADE;" json:"subtasks"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// TaskSubtask represents a checklist item under a Task.
type TaskSubtask struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TaskID      uint      `gorm:"not null;index" json:"task_id"`
	Title       string    `gorm:"size:255;not null" json:"title"`
	IsCompleted bool      `gorm:"not null;default:false" json:"is_completed"`
	Position    int       `gorm:"not null;default:0" json:"position"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NullableDate distinguishes an omitted due_date from an explicit null/empty clear or date string.
type NullableDate struct {
	Set   bool
	Value *time.Time
}

func (n *NullableDate) UnmarshalJSON(data []byte) error {
	n.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte(`""`)) {
		n.Value = nil
		return nil
	}
	var raw string
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return err
	}
	parsed, err := ParseFlexibleDate(raw)
	if err != nil {
		return err
	}
	n.Value = parsed
	return nil
}

// ParseFlexibleDate parses YYYY-MM-DD or RFC3339 date strings into *time.Time.
func ParseFlexibleDate(raw string) (*time.Time, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, nil
	}
	if t, err := time.Parse("2006-01-02", clean); err == nil {
		utc := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		return &utc, nil
	}
	if t, err := time.Parse(time.RFC3339, clean); err == nil {
		utc := t.UTC()
		return &utc, nil
	}
	return nil, fmt.Errorf("invalid date format '%s' (expected YYYY-MM-DD or RFC3339)", raw)
}

// CreateTaskRequest is the payload for creating a single task.
type CreateTaskRequest struct {
	ProjectID   uint    `json:"project_id"`
	AssigneeID  *uint   `json:"assignee_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	DueDate     *string `json:"due_date"`
}

// BulkCreateTaskRequest wraps a batch of tasks (e.g., from AI Breakdown).
type BulkCreateTaskRequest struct {
	ProjectID uint                `json:"project_id"`
	Tasks     []CreateTaskRequest `json:"tasks"`
}

// UpdateTaskRequest supports partial/inline and modal edits for a task.
type UpdateTaskRequest struct {
	Title       *string      `json:"title"`
	Description *string      `json:"description"`
	Status      *string      `json:"status"`
	Priority    *string      `json:"priority"`
	AssigneeID  NullableUint `json:"assignee_id" swaggertype:"integer"`
	DueDate     NullableDate `json:"due_date"`
}

// CreateSubtaskRequest is the payload for POST /api/v1/tasks/:id/subtasks.
type CreateSubtaskRequest struct {
	Title string `json:"title"`
}

// UpdateSubtaskRequest is the payload for PATCH /api/v1/tasks/:id/subtasks/:subtask_id.
type UpdateSubtaskRequest struct {
	Title       *string `json:"title"`
	IsCompleted *bool   `json:"is_completed"`
	Position    *int    `json:"position"`
}

// SearchProjectItem is returned in GET /api/v1/search under projects.
type SearchProjectItem struct {
	ID          uint   `json:"id"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	Key         string `json:"key"`
}

// SearchTaskItem is returned in GET /api/v1/search under tasks.
type SearchTaskItem struct {
	ID          uint   `json:"id"`
	WorkspaceID uint   `json:"workspace_id"`
	ProjectID   uint   `json:"project_id"`
	ProjectName string `json:"project_name"`
	ProjectKey  string `json:"project_key"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
}

// SearchBugItem is returned in GET /api/v1/search under bugs.
type SearchBugItem struct {
	ID          uint   `json:"id"`
	WorkspaceID uint   `json:"workspace_id"`
	ProjectID   uint   `json:"project_id"`
	ProjectName string `json:"project_name"`
	ProjectKey  string `json:"project_key"`
	BugCode     string `json:"bug_code"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Severity    string `json:"severity"`
}

// GlobalSearchResponse is returned by GET /api/v1/search.
type GlobalSearchResponse struct {
	Projects []SearchProjectItem `json:"projects"`
	Tasks    []SearchTaskItem    `json:"tasks"`
	Bugs     []SearchBugItem     `json:"bugs"`
}

// NormalizeTaskStatus maps common aliases/case variants to canonical Task status values.
func NormalizeTaskStatus(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case "to do", "todo", "to-do", "to_do":
		return TaskStatusToDo, true
	case "in progress", "inprogress", "in-progress", "in_progress":
		return TaskStatusInProgress, true
	case "done", "completed", "complete":
		return TaskStatusDone, true
	default:
		return "", false
	}
}

// NormalizePriority maps case variants to canonical Priority values.
func NormalizePriority(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case "high":
		return PriorityHigh, true
	case "medium", "med":
		return PriorityMedium, true
	case "low":
		return PriorityLow, true
	default:
		return "", false
	}
}
