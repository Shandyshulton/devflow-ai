package models

import (
	"strings"
	"time"
)

const (
	EntityTypeTask    = "task"
	EntityTypeBug     = "bug"
	EntityTypeProject = "project"
	EntityTypeAI      = "ai"
)

// Comment represents a discussion comment on a Task or Bug, with optional @mentions.
type Comment struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ProjectID        uint      `gorm:"not null;index" json:"project_id"`
	EntityType       string    `gorm:"size:32;not null;index" json:"entity_type"`
	EntityID         uint      `gorm:"not null;index" json:"entity_id"`
	UserID           uint      `gorm:"not null;index" json:"user_id"`
	User             *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Content          string    `gorm:"type:text;not null" json:"content"`
	MentionedUserIDs string    `gorm:"type:text" json:"mentioned_user_ids_raw"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CommentInfo is the API DTO for Comment responses, including author role and parsed mention IDs.
type CommentInfo struct {
	ID               uint      `json:"id"`
	ProjectID        uint      `json:"project_id"`
	EntityType       string    `json:"entity_type"`
	EntityID         uint      `json:"entity_id"`
	UserID           uint      `json:"user_id"`
	UserName         string    `json:"user_name"`
	UserEmail        string    `json:"user_email"`
	WorkspaceRole    string    `json:"workspace_role"`
	Content          string    `json:"content"`
	MentionedUserIDs []uint    `json:"mentioned_user_ids"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CreateCommentRequest is the payload for POST /api/v1/projects/:id/comments.
type CreateCommentRequest struct {
	EntityType       string `json:"entity_type"`
	EntityID         uint   `json:"entity_id"`
	Content          string `json:"content"`
	MentionedUserIDs []uint `json:"mentioned_user_ids"`
}

// UpdateCommentRequest is the payload for PATCH /api/v1/projects/:id/comments/:comment_id.
type UpdateCommentRequest struct {
	Content          string `json:"content"`
	MentionedUserIDs []uint `json:"mentioned_user_ids"`
}

// ActivityLog records an audit trail entry for project actions (task, bug, comment, AI).
type ActivityLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ProjectID   uint      `gorm:"not null;index" json:"project_id"`
	UserID      uint      `gorm:"not null;index" json:"user_id"`
	User        *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	EntityType  string    `gorm:"size:32;not null;index" json:"entity_type"`
	EntityID    *uint     `gorm:"index" json:"entity_id"`
	EntityCode  string    `gorm:"size:120" json:"entity_code"`
	Action      string    `gorm:"size:64;not null" json:"action"`
	Description string    `gorm:"type:text;not null" json:"description"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
}

// NormalizeCommentEntityType validates "task" or "bug".
func NormalizeCommentEntityType(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case EntityTypeTask, EntityTypeBug:
		return clean, true
	default:
		return "", false
	}
}

const (
	NotificationTypeMention  = "mention"
	NotificationTypeAssigned = "assigned"
)

// Notification represents an in-app notification for @mentions or task/bug assignments.
type Notification struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"not null;index" json:"user_id"`
	ActorID     uint      `gorm:"not null;index" json:"actor_id"`
	Actor       *User     `gorm:"foreignKey:ActorID" json:"actor,omitempty"`
	WorkspaceID uint      `gorm:"not null;index" json:"workspace_id"`
	ProjectID   uint      `gorm:"not null;index" json:"project_id"`
	EntityType  string    `gorm:"size:32;not null" json:"entity_type"`
	EntityID    uint      `gorm:"not null" json:"entity_id"`
	EntityCode  string    `gorm:"size:120" json:"entity_code"`
	Type        string    `gorm:"size:32;not null;index" json:"type"`
	Title       string    `gorm:"size:255;not null" json:"title"`
	Snippet     string    `gorm:"size:200" json:"snippet"`
	IsRead      bool      `gorm:"not null;default:false;index" json:"is_read"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
}

// NotificationListResponse bundles a user's notifications with total unread count.
type NotificationListResponse struct {
	Notifications []Notification `json:"notifications"`
	UnreadCount   int64          `json:"unread_count"`
}
