package handlers

import (
	"errors"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// BoardHandler handles Kanban board templates and dynamic project columns.
type BoardHandler struct {
	service *services.TemplateService
}

func NewBoardHandler(service *services.TemplateService) *BoardHandler {
	return &BoardHandler{service: service}
}

// ListTemplates godoc
// @Summary      List Kanban board templates
// @Description  Returns preset Kanban workflow templates with columns and starter tasks
// @Tags         Kanban & Templates
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  middleware.APIResponse{data=[]models.KanbanTemplate}
// @Router       /templates/kanban [get]
func (h *BoardHandler) ListTemplates(c *gin.Context) {
	templates := h.service.ListTemplates()
	middleware.RespondSuccess(c, http.StatusOK, "Kanban templates retrieved successfully", templates)
}

// ApplyTemplate godoc
// @Summary      Apply a Kanban template to a project
// @Tags         Kanban & Templates
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                          true  "Project ID"
// @Param        request  body      models.ApplyTemplateRequest  true  "Template ID"
// @Success      200      {object}  middleware.APIResponse{data=models.ApplyTemplateResponse}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /projects/{id}/apply-template [post]
func (h *BoardHandler) ApplyTemplate(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.ApplyTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	res, err := h.service.ApplyTemplate(projectID, req.TemplateID)
	if err != nil {
		if errors.Is(err, services.ErrTemplateNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Template not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to apply template", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Kanban template applied successfully", res)
}

// ListColumns godoc
// @Summary      List Kanban columns for a project
// @Tags         Kanban & Templates
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Project ID"
// @Success      200  {object}  middleware.APIResponse{data=[]models.BoardColumn}
// @Failure      400  {object}  middleware.APIResponse
// @Router       /projects/{id}/columns [get]
func (h *BoardHandler) ListColumns(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	cols, err := h.service.GetProjectColumns(projectID)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve columns", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Board columns retrieved successfully", cols)
}

// CreateColumn godoc
// @Summary      Add a custom Kanban column to a project
// @Tags         Kanban & Templates
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                         true  "Project ID"
// @Param        request  body      models.CreateColumnRequest  true  "Column payload"
// @Success      201      {object}  middleware.APIResponse{data=models.BoardColumn}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /projects/{id}/columns [post]
func (h *BoardHandler) CreateColumn(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.CreateColumnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	col, err := h.service.CreateColumn(projectID, req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create column", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Board column created successfully", col)
}

// UpdateColumn godoc
// @Summary      Update a custom Kanban column
// @Tags         Kanban & Templates
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                         true  "Project ID"
// @Param        colId    path      int                         true  "Column ID"
// @Param        request  body      models.UpdateColumnRequest  true  "Fields to update"
// @Success      200      {object}  middleware.APIResponse{data=models.BoardColumn}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /projects/{id}/columns/{colId} [patch]
func (h *BoardHandler) UpdateColumn(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	colID, ok := parseUintParam(c, "colId")
	if !ok {
		return
	}

	var req models.UpdateColumnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	col, err := h.service.UpdateColumn(projectID, colID, req)
	if err != nil {
		if errors.Is(err, services.ErrColumnNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Column not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update column", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Board column updated successfully", col)
}

// DeleteColumn godoc
// @Summary      Delete a custom Kanban column
// @Description  Deletes the column and moves any tasks inside it to the first remaining column
// @Tags         Kanban & Templates
// @Produce      json
// @Security     BearerAuth
// @Param        id     path      int  true  "Project ID"
// @Param        colId  path      int  true  "Column ID"
// @Success      200    {object}  middleware.APIResponse
// @Failure      400    {object}  middleware.APIResponse
// @Failure      404    {object}  middleware.APIResponse
// @Router       /projects/{id}/columns/{colId} [delete]
func (h *BoardHandler) DeleteColumn(c *gin.Context) {
	projectID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	colID, ok := parseUintParam(c, "colId")
	if !ok {
		return
	}

	if err := h.service.DeleteColumn(projectID, colID); err != nil {
		if errors.Is(err, services.ErrColumnNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Column not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete column", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Board column deleted successfully", gin.H{"deleted_id": colID})
}
