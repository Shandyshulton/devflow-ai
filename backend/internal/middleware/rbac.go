package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/devflow-ai/backend/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const ContextWorkspaceRoleKey = "workspaceRole"

// RequireWorkspaceRole enforces Workspace RBAC by resolving the target workspace_id
// from route params, query params, or JSON body (including via project_id/task_id/bug_id),
// and checking the authenticated user's role in workspace_members.
func RequireWorkspaceRole(db *gorm.DB, allowedRoles ...string) gin.HandlerFunc {
	allowedSet := make(map[string]bool, len(allowedRoles))
	for _, r := range allowedRoles {
		allowedSet[strings.ToLower(strings.TrimSpace(r))] = true
	}

	return func(c *gin.Context) {
		val, exists := c.Get(ContextUserIDKey)
		userID, ok := val.(uint)
		if !exists || !ok || userID == 0 {
			RespondError(c, http.StatusUnauthorized, "Unauthorized", "Missing authenticated user context")
			c.Abort()
			return
		}

		workspaceID, projectID, err := resolveWorkspaceAndProjectFromRequest(c, db)
		if err != nil {
			RespondError(c, http.StatusNotFound, "Resource not found", err.Error())
			c.Abort()
			return
		}

		var member models.WorkspaceMember
		if workspaceID > 0 {
			if err := db.Where("workspace_id = ? AND user_id = ?", workspaceID, userID).First(&member).Error; err != nil {
				RespondError(c, http.StatusForbidden, "Forbidden", "You are not a member of this workspace")
				c.Abort()
				return
			}
		} else {
			// Fallback for global routes without workspace_id/project_id (e.g. POST /ai/breakdown)
			var memberships []models.WorkspaceMember
			if err := db.Where("user_id = ?", userID).Find(&memberships).Error; err != nil || len(memberships) == 0 {
				RespondError(c, http.StatusForbidden, "Forbidden", "No workspace membership found")
				c.Abort()
				return
			}
			matched := false
			for _, m := range memberships {
				if allowedSet[strings.ToLower(m.Role)] {
					member = m
					matched = true
					break
				}
			}
			if !matched {
				RespondError(c, http.StatusForbidden, "Forbidden", "Insufficient workspace role permissions")
				c.Abort()
				return
			}
		}

		if !allowedSet[strings.ToLower(member.Role)] {
			RespondError(c, http.StatusForbidden, "Forbidden", "Insufficient permissions for your workspace role ("+member.Role+")")
			c.Abort()
			return
		}

		// Project-level isolation: member & viewer must be explicitly assigned in project_members
		if projectID > 0 && member.Role != models.WorkspaceRoleOwner && member.Role != models.WorkspaceRoleAdmin {
			var pmCount int64
			if err := db.Model(&models.ProjectMember{}).
				Where("project_id = ? AND user_id = ?", projectID, userID).
				Count(&pmCount).Error; err != nil || pmCount == 0 {
				RespondError(c, http.StatusForbidden, "Forbidden", "You do not have access to this project")
				c.Abort()
				return
			}
		}

		c.Set(ContextWorkspaceRoleKey, member.Role)
		c.Next()
	}
}

func resolveWorkspaceAndProjectFromRequest(c *gin.Context, db *gorm.DB) (uint, uint, error) {
	fullPath := c.FullPath()

	// 1. Explicit :workspace_id param or /workspaces/:id
	if wid := parsePositiveUint(c.Param("workspace_id")); wid > 0 {
		return wid, 0, nil
	}
	if strings.Contains(fullPath, "/workspaces/:id") {
		if wid := parsePositiveUint(c.Param("id")); wid > 0 {
			return wid, 0, nil
		}
	}

	// 2. Query parameters: workspace_id or project_id
	if wid := parsePositiveUint(c.Query("workspace_id")); wid > 0 {
		return wid, 0, nil
	}
	if pid := parsePositiveUint(c.Query("project_id")); pid > 0 {
		wid, err := lookupProjectWorkspace(db, pid)
		return wid, pid, err
	}

	// 3. Route param :id on /projects/:id, /tasks/:id, /bugs/:id
	if strings.Contains(fullPath, "/projects/:id") {
		if pid := parsePositiveUint(c.Param("id")); pid > 0 {
			wid, err := lookupProjectWorkspace(db, pid)
			return wid, pid, err
		}
	}
	if strings.Contains(fullPath, "/tasks/:id") {
		if tid := parsePositiveUint(c.Param("id")); tid > 0 {
			var task models.Task
			if err := db.Select("project_id").First(&task, tid).Error; err != nil {
				return 0, 0, err
			}
			wid, err := lookupProjectWorkspace(db, task.ProjectID)
			return wid, task.ProjectID, err
		}
	}
	if strings.Contains(fullPath, "/bugs/:id") {
		if bid := parsePositiveUint(c.Param("id")); bid > 0 {
			var bug models.Bug
			if err := db.Select("project_id").First(&bug, bid).Error; err != nil {
				return 0, 0, err
			}
			wid, err := lookupProjectWorkspace(db, bug.ProjectID)
			return wid, bug.ProjectID, err
		}
	}

	// 4. Peek JSON body for workspace_id or project_id (e.g. POST /projects, /tasks, /bugs, /ai/chat)
	if c.Request.Body != nil && (c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut || c.Request.Method == http.MethodPatch) {
		bodyBytes, err := io.ReadAll(c.Request.Body)
		if err == nil && len(bodyBytes) > 0 {
			c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

			var bodyMeta struct {
				WorkspaceID uint `json:"workspace_id"`
				ProjectID   uint `json:"project_id"`
			}
			if json.Unmarshal(bodyBytes, &bodyMeta) == nil {
				if bodyMeta.WorkspaceID > 0 {
					return bodyMeta.WorkspaceID, 0, nil
				}
				if bodyMeta.ProjectID > 0 {
					wid, err := lookupProjectWorkspace(db, bodyMeta.ProjectID)
					return wid, bodyMeta.ProjectID, err
				}
			}
		}
	}

	return 0, 0, nil
}

func lookupProjectWorkspace(db *gorm.DB, projectID uint) (uint, error) {
	var proj models.Project
	if err := db.Select("workspace_id").First(&proj, projectID).Error; err != nil {
		return 0, err
	}
	return proj.WorkspaceID, nil
}

func parsePositiveUint(raw string) uint {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	v, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil || v == 0 {
		return 0
	}
	return uint(v)
}
