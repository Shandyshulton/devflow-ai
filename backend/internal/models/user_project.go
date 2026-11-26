package models

import (
	"bytes"
	"encoding/json"
	"time"
)

const (
	UserRoleDeveloper = "developer"
	UserRoleAdmin     = "admin"
)

// User represents a registered developer account.
type User struct {
	ID                     uint      `gorm:"primaryKey" json:"id"`
	Name                   string    `gorm:"size:120;not null" json:"name"`
	Email                  string    `gorm:"size:180;uniqueIndex;not null" json:"email"`
	PasswordHash           string    `gorm:"size:255;not null" json:"-"`
	Role                   string    `gorm:"size:32;not null;default:'developer'" json:"role"`
	AvatarColor            string    `gorm:"size:20;not null;default:'#4F46E5'" json:"avatar_color"`
	JobTitle               string    `gorm:"size:120" json:"job_title"`
	EmailNotifications     bool      `gorm:"not null;default:true" json:"email_notifications"`
	HasCompletedOnboarding bool      `gorm:"not null;default:false" json:"has_completed_onboarding"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// UpdateProfileRequest is the payload for PATCH /api/v1/auth/profile.
type UpdateProfileRequest struct {
	Name               *string `json:"name"`
	JobTitle           *string `json:"job_title"`
	AvatarColor        *string `json:"avatar_color"`
	EmailNotifications *bool   `json:"email_notifications"`
}

// ChangePasswordRequest is the payload for PATCH /api/v1/auth/password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	ConfirmPassword string `json:"confirm_password"`
}

// OnboardingSetupRequest is the payload for POST /api/v1/ai/onboarding-setup.
type OnboardingSetupRequest struct {
	WorkspaceName    string `json:"workspace_name"`
	UserRoleFocus    string `json:"user_role_focus"`
	ProjectName      string `json:"project_name"`
	ProjectType      string `json:"project_type"`
	WorkflowTemplate string `json:"workflow_template"`
	ProjectGoal      string `json:"project_goal"`
}

// OnboardingSetupResponse is returned by POST /api/v1/ai/onboarding-setup.
type OnboardingSetupResponse struct {
	Workspace    WorkspaceWithRole `json:"workspace"`
	Project      Project           `json:"project"`
	TasksCreated int               `json:"tasks_created"`
	AIGenerated  bool              `json:"ai_generated"`
	Model        string            `json:"model"`
}

// RegisterRequest is the payload for POST /api/v1/auth/register.
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest is the payload for POST /api/v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResponse is returned upon successful login or registration.
type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// Project represents an isolated workspace board containing tasks and bugs.
type Project struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	WorkspaceID uint       `gorm:"not null;default:1;index" json:"workspace_id"`
	Workspace   *Workspace `gorm:"foreignKey:WorkspaceID" json:"workspace,omitempty"`
	Name        string     `gorm:"size:150;not null" json:"name"`
	Description string     `gorm:"type:text" json:"description"`
	Key         string     `gorm:"size:16;uniqueIndex;not null" json:"key"`
	OwnerID     uint       `gorm:"not null;index" json:"owner_id"`
	Owner       *User      `gorm:"foreignKey:OwnerID" json:"owner,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// CreateProjectRequest is the payload for POST /api/v1/projects.
type CreateProjectRequest struct {
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Key         string `json:"key"`
}

// NullableUint distinguishes an omitted JSON field from an explicit `null` or `0` value
// so PATCH/PUT requests can cleanly clear nullable foreign keys (e.g. assignee_id, task_id).
type NullableUint struct {
	Set   bool
	Value *uint
}

func (n *NullableUint) UnmarshalJSON(data []byte) error {
	n.Set = true
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		n.Value = nil
		return nil
	}
	var val uint
	if err := json.Unmarshal(trimmed, &val); err != nil {
		return err
	}
	if val == 0 {
		n.Value = nil
		return nil
	}
	n.Value = &val
	return nil
}
