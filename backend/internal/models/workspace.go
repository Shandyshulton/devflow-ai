package models

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

const (
	WorkspaceRoleOwner  = "owner"
	WorkspaceRoleAdmin  = "admin"
	WorkspaceRoleMember = "member"
	WorkspaceRoleViewer = "viewer"

	WorkspaceVisibilityPrivate = "private"
	WorkspaceVisibilityPublic  = "public"

	InvitationStatusPending  = "pending"
	InvitationStatusAccepted = "accepted"
	InvitationStatusExpired  = "expired"
)

// Workspace represents a multi-user tenant boundary containing Projects and Members.
type Workspace struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:150;not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	OwnerID     uint      `gorm:"not null;index" json:"owner_id"`
	Owner       *User     `gorm:"foreignKey:OwnerID" json:"owner,omitempty"`
	Visibility  string    `gorm:"size:20;not null;default:'private'" json:"visibility"`
	InviteCode  string    `gorm:"size:32;uniqueIndex" json:"invite_code"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// WorkspaceMember maps a User to a Workspace with a specific RBAC role.
type WorkspaceMember struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	WorkspaceID uint       `gorm:"not null;uniqueIndex:idx_workspace_user" json:"workspace_id"`
	Workspace   *Workspace `gorm:"foreignKey:WorkspaceID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"workspace,omitempty"`
	UserID      uint       `gorm:"not null;uniqueIndex:idx_workspace_user;index" json:"user_id"`
	User        *User      `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"user,omitempty"`
	Role        string     `gorm:"size:32;not null;default:'member'" json:"role"`
	JoinedAt    time.Time  `gorm:"not null" json:"joined_at"`
}

// WorkspaceInvitation represents an email invitation to join a workspace (with optional project assignments).
type WorkspaceInvitation struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	WorkspaceID uint       `gorm:"not null;index" json:"workspace_id"`
	Workspace   *Workspace `gorm:"foreignKey:WorkspaceID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"workspace,omitempty"`
	Email       string     `gorm:"size:255;not null;index" json:"email"`
	Role        string     `gorm:"size:32;not null;default:'member'" json:"role"`
	ProjectIDs  string     `gorm:"type:text" json:"project_ids"`
	Token       string     `gorm:"size:64;uniqueIndex;not null" json:"token"`
	InvitedBy   uint       `gorm:"not null;index" json:"invited_by"`
	Inviter     *User      `gorm:"foreignKey:InvitedBy" json:"inviter,omitempty"`
	Status      string     `gorm:"size:20;not null;default:'pending'" json:"status"`
	ExpiresAt   time.Time  `gorm:"not null" json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// ProjectMember maps a WorkspaceMember user to a specific Project for project-level isolation.
type ProjectMember struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ProjectID uint      `gorm:"not null;uniqueIndex:idx_project_user" json:"project_id"`
	Project   *Project  `gorm:"foreignKey:ProjectID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"project,omitempty"`
	UserID    uint      `gorm:"not null;uniqueIndex:idx_project_user;index" json:"user_id"`
	User      *User     `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"user,omitempty"`
	AddedBy   uint      `gorm:"not null" json:"added_by"`
	CreatedAt time.Time `json:"created_at"`
}

// ProjectSummary is a compact project reference attached to workspace member responses.
type ProjectSummary struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

// WorkspaceWithRole includes the authenticated user's active role and visibility info.
type WorkspaceWithRole struct {
	ID              uint      `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	OwnerID         uint      `json:"owner_id"`
	Visibility      string    `json:"visibility"`
	InviteCode      string    `json:"invite_code"`
	CurrentUserRole string    `json:"current_user_role"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// WorkspaceMemberInfo represents a member row returned by GET /workspaces/:id/members.
type WorkspaceMemberInfo struct {
	ID          uint             `json:"id"`
	WorkspaceID uint             `json:"workspace_id"`
	UserID      uint             `json:"user_id"`
	Name        string           `json:"name"`
	Email       string           `json:"email"`
	Role        string           `json:"role"`
	JoinedAt    time.Time        `json:"joined_at"`
	Projects    []ProjectSummary `json:"projects"`
}

// ProjectMemberInfo represents a member row returned by GET /projects/:id/members.
type ProjectMemberInfo struct {
	ID        uint      `json:"id"`
	ProjectID uint      `json:"project_id"`
	UserID    uint      `json:"user_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"` // workspace role
	AddedBy   uint      `json:"added_by"`
	CreatedAt time.Time `json:"created_at"`
}

// InvitationInfo is the DTO returned for invitation listing and public token lookup.
type InvitationInfo struct {
	ID            uint             `json:"id"`
	WorkspaceID   uint             `json:"workspace_id"`
	WorkspaceName string           `json:"workspace_name"`
	Email         string           `json:"email"`
	Role          string           `json:"role"`
	ProjectIDs    []uint           `json:"project_ids"`
	Projects      []ProjectSummary `json:"projects"`
	Token         string           `json:"token,omitempty"`
	InviteURL     string           `json:"invite_url,omitempty"`
	Status        string           `json:"status"`
	IsRegistered  bool             `json:"is_registered"`
	ExpiresAt     time.Time        `json:"expires_at"`
	CreatedAt     time.Time        `json:"created_at"`
}

// CreateWorkspaceRequest is the payload for POST /api/v1/workspaces.
type CreateWorkspaceRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Visibility  string `json:"visibility"`
}

// UpdateWorkspaceVisibilityRequest is the payload for PATCH /api/v1/workspaces/:id/visibility.
type UpdateWorkspaceVisibilityRequest struct {
	Visibility     string `json:"visibility"`
	RegenerateCode bool   `json:"regenerate_code"`
}

// AddWorkspaceMemberRequest is the payload for POST /api/v1/workspaces/:id/members.
type AddWorkspaceMemberRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// UpdateWorkspaceMemberRoleRequest is the payload for PATCH /api/v1/workspaces/:id/members/:user_id.
type UpdateWorkspaceMemberRoleRequest struct {
	Role string `json:"role"`
}

// TransferOwnershipRequest is the payload for POST /api/v1/workspaces/:id/transfer-ownership.
type TransferOwnershipRequest struct {
	NewOwnerID uint `json:"new_owner_id"`
}

// CreateInvitationRequest is the payload for POST /api/v1/workspaces/:id/invitations.
type CreateInvitationRequest struct {
	Email      string `json:"email"`
	Role       string `json:"role"`
	ProjectIDs []uint `json:"project_ids"`
}

// AcceptInvitationRequest is the payload for POST /api/v1/invitations/accept.
type AcceptInvitationRequest struct {
	Token string `json:"token"`
}

// AddProjectMemberRequest is the payload for POST /api/v1/projects/:id/members.
type AddProjectMemberRequest struct {
	UserID uint `json:"user_id"`
}

// NormalizeWorkspaceRole validates and normalizes a workspace RBAC role.
func NormalizeWorkspaceRole(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case WorkspaceRoleOwner, WorkspaceRoleAdmin, WorkspaceRoleMember, WorkspaceRoleViewer:
		return clean, true
	default:
		return "", false
	}
}

// NormalizeWorkspaceVisibility validates and normalizes workspace visibility.
func NormalizeWorkspaceVisibility(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case WorkspaceVisibilityPrivate, WorkspaceVisibilityPublic:
		return clean, true
	default:
		return "", false
	}
}

// GenerateRandomHexCode returns a cryptographically random hex string of length n.
func GenerateRandomHexCode(n int) string {
	byteLen := (n + 1) / 2
	if byteLen < 1 {
		byteLen = 6
	}
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000000")))[:n]
	}
	out := hex.EncodeToString(b)
	if len(out) > n {
		return out[:n]
	}
	return out
}
