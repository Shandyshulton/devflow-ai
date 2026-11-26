package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// ActivityCommentHandler handles HTTP requests for Project Activity Logs and Task/Bug Comments.
type ActivityCommentHandler struct {
	activityService *services.ActivityService
	commentService  *services.CommentService
}

func NewActivityCommentHandler(activityService *services.ActivityService, commentService *services.CommentService) *ActivityCommentHandler {
	return &ActivityCommentHandler{
		activityService: activityService,
		commentService:  commentService,
	}
}

// ListActivities handles GET /api/v1/projects/:id/activities.
func (h *ActivityCommentHandler) ListActivities(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	entityType := c.Query("entity_type")
	entityID, ok := parseOptionalUintQuery(c, "entity_id")
	if !ok {
		return
	}

	limit := 20
	if rawLimit := c.Query("limit"); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	logs, err := h.activityService.List(projectID, entityType, entityID, limit)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve activities", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Project activities retrieved successfully", logs)
}

// ListComments handles GET /api/v1/projects/:id/comments?entity_type=...&entity_id=...
func (h *ActivityCommentHandler) ListComments(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	entityType := c.Query("entity_type")
	entityID, ok := parseOptionalUintQuery(c, "entity_id")
	if !ok {
		return
	}

	comments, err := h.commentService.List(projectID, entityType, entityID)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve comments", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Comments retrieved successfully", comments)
}

// CreateComment handles POST /api/v1/projects/:id/comments (Owner, Admin, Member).
func (h *ActivityCommentHandler) CreateComment(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	comment, err := h.commentService.Create(projectID, userID, req)
	if err != nil {
		if errors.Is(err, services.ErrEntityNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Target entity not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create comment", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, "Comment added successfully", comment)
}

// UpdateComment handles PATCH /api/v1/projects/:id/comments/:comment_id.
func (h *ActivityCommentHandler) UpdateComment(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	commentID, ok := parseUintParam(c, "comment_id")
	if !ok {
		return
	}

	var req models.UpdateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	wsRole := c.GetString(middleware.ContextWorkspaceRoleKey)
	comment, err := h.commentService.Update(projectID, commentID, userID, wsRole, req)
	if err != nil {
		if errors.Is(err, services.ErrCommentNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Comment not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrCommentForbidden) {
			middleware.RespondError(c, http.StatusForbidden, "Forbidden", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update comment", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Comment updated successfully", comment)
}

// DeleteComment handles DELETE /api/v1/projects/:id/comments/:comment_id.
func (h *ActivityCommentHandler) DeleteComment(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	commentID, ok := parseUintParam(c, "comment_id")
	if !ok {
		return
	}

	wsRole := c.GetString(middleware.ContextWorkspaceRoleKey)
	if err := h.commentService.Delete(projectID, commentID, userID, wsRole); err != nil {
		if errors.Is(err, services.ErrCommentNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Comment not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrCommentForbidden) {
			middleware.RespondError(c, http.StatusForbidden, "Forbidden", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete comment", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Comment deleted successfully", gin.H{"deleted_id": commentID})
}
