package models

import "time"

// BoardColumn represents a customizable Kanban column belonging to a Project.
type BoardColumn struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ProjectID uint      `gorm:"not null;index" json:"project_id"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Slug      string    `gorm:"size:64;not null;index" json:"slug"`
	Position  int       `gorm:"not null;default:0" json:"position"`
	IsDone    bool      `gorm:"not null;default:false" json:"is_done"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TemplateColumnDef describes a preset column in a Kanban template.
type TemplateColumnDef struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Position int    `json:"position"`
	IsDone   bool   `json:"is_done"`
}

// TemplateTaskDef describes an initial starter task in a Kanban template.
type TemplateTaskDef struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
}

// KanbanTemplate represents a reusable Kanban workflow preset.
type KanbanTemplate struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Columns     []TemplateColumnDef `json:"columns"`
	Tasks       []TemplateTaskDef   `json:"tasks"`
}

// ApplyTemplateRequest is the payload for POST /api/v1/projects/:id/apply-template.
type ApplyTemplateRequest struct {
	TemplateID string `json:"template_id"`
}

// ApplyTemplateResponse is returned after applying a Kanban template to a project.
type ApplyTemplateResponse struct {
	TemplateID string        `json:"template_id"`
	Columns    []BoardColumn `json:"columns"`
	Tasks      []Task        `json:"tasks"`
}

// CreateColumnRequest is the payload for POST /api/v1/projects/:id/columns.
type CreateColumnRequest struct {
	Name     string `json:"name"`
	Position *int   `json:"position"`
	IsDone   bool   `json:"is_done"`
}

// UpdateColumnRequest is the payload for PATCH /api/v1/projects/:id/columns/:colId.
type UpdateColumnRequest struct {
	Name     *string `json:"name"`
	Position *int    `json:"position"`
	IsDone   *bool   `json:"is_done"`
}
