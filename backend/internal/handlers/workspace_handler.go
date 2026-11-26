package handlers

import (
	"errors"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// WorkspaceHandler handles workspace CRUD and RBAC member management.
type WorkspaceHandler struct {
	service *services.WorkspaceService
}

func NewWorkspaceHandler(service *services.WorkspaceService) *WorkspaceHandler {
	return &WorkspaceHandler{service: service}
}

// List godoc
// @Summary      List user workspaces
// @Description  Returns workspaces the authenticated user belongs to along with current_user_role
// @Tags         Workspaces
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  middleware.APIResponse{data=[]models.WorkspaceWithRole}
// @Router       /workspaces [get]
func (h *WorkspaceHandler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	workspaces, err := h.service.ListForUser(userID)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve workspaces", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Workspaces retrieved successfully", workspaces)
}

// GetByID godoc
// @Summary      Get workspace details
// @Tags         Workspaces
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Workspace ID"
// @Success      200  {object}  middleware.APIResponse{data=models.WorkspaceWithRole}
// @Failure      404  {object}  middleware.APIResponse
// @Router       /workspaces/{id} [get]
func (h *WorkspaceHandler) GetByID(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	ws, err := h.service.GetByIDForUser(wsID, userID)
	if err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve workspace", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Workspace retrieved successfully", ws)
}

// Create godoc
// @Summary      Create a new workspace
// @Description  Creates a workspace and assigns the creator as owner
// @Tags         Workspaces
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.CreateWorkspaceRequest  true  "Workspace payload"
// @Success      201      {object}  middleware.APIResponse{data=models.WorkspaceWithRole}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /workspaces [post]
func (h *WorkspaceHandler) Create(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.CreateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	ws, err := h.service.Create(userID, req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create workspace", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Workspace created successfully", ws)
}

// Delete godoc
// @Summary      Delete a workspace (Owner only)
// @Tags         Workspaces
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Workspace ID"
// @Success      200  {object}  middleware.APIResponse
// @Failure      403  {object}  middleware.APIResponse
// @Failure      404  {object}  middleware.APIResponse
// @Router       /workspaces/{id} [delete]
func (h *WorkspaceHandler) Delete(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(wsID); err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete workspace", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Workspace deleted successfully", gin.H{"deleted_id": wsID})
}

// TransferOwnership godoc
// @Summary      Transfer workspace ownership (Owner only)
// @Tags         Workspaces
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                             true  "Workspace ID"
// @Param        request  body      models.TransferOwnershipRequest true  "Target member user_id"
// @Success      200      {object}  middleware.APIResponse
// @Failure      400      {object}  middleware.APIResponse
// @Failure      403      {object}  middleware.APIResponse
// @Router       /workspaces/{id}/transfer-ownership [post]
func (h *WorkspaceHandler) TransferOwnership(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.TransferOwnershipRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	if err := h.service.TransferOwnership(wsID, userID, req.NewOwnerID); err != nil {
		if errors.Is(err, services.ErrMemberNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Member not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to transfer ownership", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Workspace ownership transferred successfully", gin.H{"new_owner_id": req.NewOwnerID})
}

// ListMembers godoc
// @Summary      List workspace members
// @Tags         Workspaces
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Workspace ID"
// @Success      200  {object}  middleware.APIResponse{data=[]models.WorkspaceMemberInfo}
// @Router       /workspaces/{id}/members [get]
func (h *WorkspaceHandler) ListMembers(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	members, err := h.service.ListMembers(wsID)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve workspace members", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Workspace members retrieved successfully", members)
}

// AddMember godoc
// @Summary      Invite or add member to workspace by email (Owner & Admin)
// @Tags         Workspaces
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                               true  "Workspace ID"
// @Param        request  body      models.AddWorkspaceMemberRequest  true  "Email & role"
// @Success      201      {object}  middleware.APIResponse{data=models.WorkspaceMemberInfo}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Failure      409      {object}  middleware.APIResponse
// @Router       /workspaces/{id}/members [post]
func (h *WorkspaceHandler) AddMember(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.AddWorkspaceMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	member, err := h.service.AddMemberByEmail(wsID, req)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "User not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrMemberAlreadyExist) {
			middleware.RespondError(c, http.StatusConflict, "Already a member", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to add member", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Workspace member added successfully", member)
}

// UpdateMemberRole godoc
// @Summary      Update member role in workspace (Owner & Admin)
// @Tags         Workspaces
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                                      true  "Workspace ID"
// @Param        user_id  path      int                                      true  "Target User ID"
// @Param        request  body      models.UpdateWorkspaceMemberRoleRequest  true  "New role"
// @Success      200      {object}  middleware.APIResponse{data=models.WorkspaceMemberInfo}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /workspaces/{id}/members/{user_id} [patch]
func (h *WorkspaceHandler) UpdateMemberRole(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseUintParam(c, "user_id")
	if !ok {
		return
	}

	var req models.UpdateWorkspaceMemberRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	member, err := h.service.UpdateMemberRole(wsID, targetUserID, req.Role)
	if err != nil {
		if errors.Is(err, services.ErrMemberNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Member not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrLastOwner) || errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Role update rejected", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update member role", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Member role updated successfully", member)
}

// RemoveMember godoc
// @Summary      Remove a member from workspace (Owner & Admin)
// @Tags         Workspaces
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int  true  "Workspace ID"
// @Param        user_id  path      int  true  "Target User ID"
// @Success      200      {object}  middleware.APIResponse
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /workspaces/{id}/members/{user_id} [delete]
func (h *WorkspaceHandler) RemoveMember(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseUintParam(c, "user_id")
	if !ok {
		return
	}

	if err := h.service.RemoveMember(wsID, targetUserID); err != nil {
		if errors.Is(err, services.ErrMemberNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Member not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrLastOwner) {
			middleware.RespondError(c, http.StatusBadRequest, "Cannot remove last owner", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to remove member", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Member removed successfully", gin.H{"removed_user_id": targetUserID})
}

// UpdateVisibility handles PATCH /api/v1/workspaces/:id/visibility (Owner & Admin).
func (h *WorkspaceHandler) UpdateVisibility(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.UpdateWorkspaceVisibilityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	ws, err := h.service.UpdateVisibility(wsID, userID, req)
	if err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update workspace visibility", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Workspace visibility updated successfully", ws)
}

// CreateInvitation handles POST /api/v1/workspaces/:id/invitations (Owner & Admin).
func (h *WorkspaceHandler) CreateInvitation(c *gin.Context) {
	inviterID, ok := currentUserID(c)
	if !ok {
		return
	}
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.CreateInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	inv, err := h.service.CreateInvitation(wsID, inviterID, req)
	if err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrMemberAlreadyExist) {
			middleware.RespondError(c, http.StatusConflict, "User is already a member", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create invitation", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, "Invitation created successfully", inv)
}

// ListInvitations handles GET /api/v1/workspaces/:id/invitations (Owner & Admin).
func (h *WorkspaceHandler) ListInvitations(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	invs, err := h.service.ListInvitations(wsID)
	if err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to list invitations", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Invitations retrieved successfully", invs)
}

// RevokeInvitation handles DELETE /api/v1/workspaces/:id/invitations/:inv_id (Owner & Admin).
func (h *WorkspaceHandler) RevokeInvitation(c *gin.Context) {
	wsID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	invID, ok := parseUintParam(c, "inv_id")
	if !ok {
		return
	}

	if err := h.service.RevokeInvitation(wsID, invID); err != nil {
		if errors.Is(err, services.ErrInvitationNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Invitation not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to revoke invitation", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Invitation revoked successfully", gin.H{"deleted_id": invID})
}

// GetInvitationByToken handles public GET /api/v1/invitations/:token.
func (h *WorkspaceHandler) GetInvitationByToken(c *gin.Context) {
	token := c.Param("token")
	inv, err := h.service.GetInvitationByToken(token)
	if err != nil {
		if errors.Is(err, services.ErrInvitationNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Invitation not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrInvitationExpired) {
			middleware.RespondError(c, http.StatusGone, "Invitation expired", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to check invitation", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Invitation retrieved successfully", inv)
}

// AcceptInvitation handles authenticated POST /api/v1/invitations/accept.
func (h *WorkspaceHandler) AcceptInvitation(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.AcceptInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	ws, err := h.service.AcceptInvitation(userID, req.Token)
	if err != nil {
		if errors.Is(err, services.ErrInvitationNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Invitation not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrInvitationExpired) {
			middleware.RespondError(c, http.StatusGone, "Invitation expired", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Cannot accept invitation", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to accept invitation", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Invitation accepted successfully", ws)
}

// JoinPublicWorkspace handles authenticated POST /api/v1/workspaces/join/:invite_code.
func (h *WorkspaceHandler) JoinPublicWorkspace(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	code := c.Param("invite_code")

	ws, err := h.service.JoinPublicWorkspace(userID, code)
	if err != nil {
		if errors.Is(err, services.ErrWorkspaceNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Workspace not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrWorkspacePrivate) {
			middleware.RespondError(c, http.StatusForbidden, "Workspace is private", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to join workspace", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Joined public workspace successfully", ws)
}
