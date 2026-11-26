package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// ProjectHandler handles multi-project listing, creation, and deletion.
type ProjectHandler struct {
	service *services.ProjectService
}

func NewProjectHandler(service *services.ProjectService) *ProjectHandler {
	return &ProjectHandler{service: service}
}

// List godoc
// @Summary      List workspace projects
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        workspace_id  query     int  false  "Filter by Workspace ID"
// @Success      200           {object}  middleware.APIResponse{data=[]models.Project}
// @Failure      401           {object}  middleware.APIResponse
// @Router       /projects [get]
func (h *ProjectHandler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	workspaceID, ok := parseOptionalUintQuery(c, "workspace_id")
	if !ok {
		return
	}

	projects, err := h.service.List(userID, workspaceID)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve projects", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Projects retrieved successfully", projects)
}

// Create godoc
// @Summary      Create a new project (Owner & Admin)
// @Tags         Projects
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.CreateProjectRequest  true  "Project payload"
// @Success      201      {object}  middleware.APIResponse{data=models.Project}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      403      {object}  middleware.APIResponse
// @Failure      409      {object}  middleware.APIResponse
// @Router       /projects [post]
func (h *ProjectHandler) Create(c *gin.Context) {
	ownerID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	project, err := h.service.Create(ownerID, req)
	if err != nil {
		if errors.Is(err, services.ErrProjectKeyTaken) {
			middleware.RespondError(c, http.StatusConflict, "Project key already in use", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create project", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Project created successfully", project)
}

// Delete godoc
// @Summary      Delete a project (Owner & Admin)
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Project ID"
// @Success      200  {object}  middleware.APIResponse
// @Failure      403  {object}  middleware.APIResponse
// @Failure      404  {object}  middleware.APIResponse
// @Router       /projects/{id} [delete]
func (h *ProjectHandler) Delete(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(projectID); err != nil {
		if errors.Is(err, services.ErrProjectNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Project not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete project", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Project deleted successfully", gin.H{"deleted_id": projectID})
}

// ListMembers godoc
// @Summary      List project members
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Project ID"
// @Success      200  {object}  middleware.APIResponse{data=[]models.ProjectMemberInfo}
// @Router       /projects/{id}/members [get]
func (h *ProjectHandler) ListMembers(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	members, err := h.service.ListMembers(projectID)
	if err != nil {
		if errors.Is(err, services.ErrProjectNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Project not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve project members", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Project members retrieved successfully", members)
}

// AddMember godoc
// @Summary      Add workspace member to project (Owner & Admin)
// @Tags         Projects
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                             true  "Project ID"
// @Param        request  body      models.AddProjectMemberRequest  true  "User ID payload"
// @Success      201      {object}  middleware.APIResponse{data=models.ProjectMemberInfo}
// @Router       /projects/{id}/members [post]
func (h *ProjectHandler) AddMember(c *gin.Context) {
	addedBy, ok := currentUserID(c)
	if !ok {
		return
	}
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.AddProjectMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	member, err := h.service.AddMember(projectID, req.UserID, addedBy)
	if err != nil {
		if errors.Is(err, services.ErrProjectNotFound) || errors.Is(err, services.ErrMemberNotFound) {
			middleware.RespondError(c, http.StatusBadRequest, "Cannot add project member", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to add project member", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, "Project member added successfully", member)
}

// RemoveMember godoc
// @Summary      Remove member from project (Owner & Admin)
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int  true  "Project ID"
// @Param        user_id  path      int  true  "User ID"
// @Success      200      {object}  middleware.APIResponse
// @Router       /projects/{id}/members/{user_id} [delete]
func (h *ProjectHandler) RemoveMember(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseUintParam(c, "user_id")
	if !ok {
		return
	}

	if err := h.service.RemoveMember(projectID, targetUserID); err != nil {
		if errors.Is(err, services.ErrMemberNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Project member not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to remove project member", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Project member removed successfully", gin.H{"removed_user_id": targetUserID})
}

// ExportCSV handles GET /api/v1/projects/:id/export/csv.
func (h *ProjectHandler) ExportCSV(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	data, filename, err := h.service.ExportCSV(projectID)
	if err != nil {
		if errors.Is(err, services.ErrProjectNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Project not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to export project CSV", err.Error())
		return
	}

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}
