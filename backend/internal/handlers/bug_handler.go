package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// BugHandler handles HTTP requests for Bug Tracking, AI Bug Analysis, and Bug-to-Task conversion.
type BugHandler struct {
	service     *services.BugService
	taskService *services.TaskService
	aiService   *services.AIService
	db          *gorm.DB
	notifSvc    *services.NotificationService
}

func NewBugHandler(service *services.BugService, taskService *services.TaskService, aiService *services.AIService, db *gorm.DB, notifSvc *services.NotificationService) *BugHandler {
	return &BugHandler{
		service:     service,
		taskService: taskService,
		aiService:   aiService,
		db:          db,
		notifSvc:    notifSvc,
	}
}

// List godoc
// @Summary      List and filter bug reports
// @Tags         Bugs
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int     false  "Project ID"
// @Param        search      query     string  false  "Search by Title or BugCode"
// @Param        status      query     string  false  "Status (Open, In Progress, Resolved)"
// @Param        severity    query     string  false  "Severity (Critical, High, Medium, Low)"
// @Param        priority    query     string  false  "Priority (High, Medium, Low)"
// @Success      200         {object}  middleware.APIResponse{data=[]models.Bug}
// @Failure      400         {object}  middleware.APIResponse
// @Router       /bugs [get]
func (h *BugHandler) List(c *gin.Context) {
	projectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}

	filter := services.BugFilter{
		ProjectID: projectID,
		Search:    c.Query("search"),
		Status:    c.Query("status"),
		Severity:  c.Query("severity"),
		Priority:  c.Query("priority"),
	}

	bugs, err := h.service.List(filter)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Invalid filter parameter", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve bugs", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Bugs retrieved successfully", bugs)
}

// GetByID godoc
// @Summary      Get bug by ID
// @Tags         Bugs
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Bug ID"
// @Success      200  {object}  middleware.APIResponse{data=models.Bug}
// @Failure      404  {object}  middleware.APIResponse
// @Router       /bugs/{id} [get]
func (h *BugHandler) GetByID(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	bug, err := h.service.GetByID(id)
	if err != nil {
		if errors.Is(err, services.ErrBugNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Bug not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve bug", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Bug retrieved successfully", bug)
}

// Create godoc
// @Summary      Report a new bug
// @Tags         Bugs
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.CreateBugRequest  true  "Bug report payload"
// @Success      201      {object}  middleware.APIResponse{data=models.Bug}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /bugs [post]
func (h *BugHandler) Create(c *gin.Context) {
	var req models.CreateBugRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	bug, err := h.service.Create(req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to report bug", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok {
		bid := bug.ID
		services.LogProjectActivity(
			h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
			"created",
			fmt.Sprintf("reported bug %s: %s", bug.BugCode, bug.Title),
		)
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Bug reported successfully", bug)
}

// Update godoc
// @Summary      Update bug report (full PUT or partial PATCH)
// @Tags         Bugs
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                      true  "Bug ID"
// @Param        request  body      models.UpdateBugRequest  true  "Bug fields to update"
// @Success      200      {object}  middleware.APIResponse{data=models.Bug}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /bugs/{id} [put]
// @Router       /bugs/{id} [patch]
func (h *BugHandler) Update(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.UpdateBugRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	beforeBug, _ := h.service.GetByID(id)

	bug, err := h.service.Update(id, req)
	if err != nil {
		if errors.Is(err, services.ErrBugNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Bug not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update bug", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok && beforeBug != nil {
		bid := bug.ID
		if beforeBug.Status != bug.Status {
			services.LogProjectActivity(
				h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
				"status_changed",
				fmt.Sprintf("changed status of bug %s from %s to %s", bug.BugCode, beforeBug.Status, bug.Status),
			)
		}
		if beforeBug.Severity != bug.Severity {
			services.LogProjectActivity(
				h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
				"severity_changed",
				fmt.Sprintf("changed severity of bug %s from %s to %s", bug.BugCode, beforeBug.Severity, bug.Severity),
			)
		}
		if beforeBug.Priority != bug.Priority {
			services.LogProjectActivity(
				h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
				"priority_changed",
				fmt.Sprintf("changed priority of bug %s from %s to %s", bug.BugCode, beforeBug.Priority, bug.Priority),
			)
		}
		if !uintPtrEqual(beforeBug.AssigneeID, bug.AssigneeID) {
			assigneeName := "Unassigned"
			if bug.Assignee != nil && bug.Assignee.Name != "" {
				assigneeName = bug.Assignee.Name
			}
			services.LogProjectActivity(
				h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
				"assigned",
				fmt.Sprintf("assigned bug %s to %s", bug.BugCode, assigneeName),
			)
			if h.notifSvc != nil && bug.AssigneeID != nil {
				h.notifSvc.CreateAssignedNotification(
					bug.ProjectID, uid, *bug.AssigneeID,
					models.EntityTypeBug, bug.ID, bug.BugCode, bug.Title,
				)
			}
		}
	}

	h.syncLinkedTaskFromBug(c, bug, req)

	middleware.RespondSuccess(c, http.StatusOK, "Bug updated successfully", bug)
}

func (h *BugHandler) syncLinkedTaskFromBug(c *gin.Context, bug *models.Bug, req models.UpdateBugRequest) {
	if h.db == nil || bug == nil || bug.TaskID == nil || *bug.TaskID == 0 {
		return
	}
	var linkedTask models.Task
	if err := h.db.First(&linkedTask, *bug.TaskID).Error; err != nil {
		return
	}

	uid, hasUID := optionalCurrentUserID(c)
	updates := map[string]interface{}{}

	if req.AssigneeID.Set && !uintPtrEqual(linkedTask.AssigneeID, bug.AssigneeID) {
		updates["assignee_id"] = bug.AssigneeID
		if hasUID && bug.AssigneeID != nil && h.notifSvc != nil {
			h.notifSvc.CreateAssignedNotification(
				linkedTask.ProjectID, uid, *bug.AssigneeID,
				models.EntityTypeTask, linkedTask.ID, linkedTask.Title, linkedTask.Title,
			)
		}
	}

	if req.Status != nil && bug.Status == models.BugStatusResolved {
		doneSlug := "done"
		var doneCol models.BoardColumn
		if err := h.db.Where("project_id = ? AND is_done = ?", bug.ProjectID, true).
			Order("position DESC, id DESC").First(&doneCol).Error; err == nil && doneCol.Slug != "" {
			doneSlug = doneCol.Slug
		}
		if linkedTask.Status != doneSlug {
			updates["status"] = doneSlug
			if hasUID {
				tid := linkedTask.ID
				services.LogProjectActivity(
					h.db, linkedTask.ProjectID, uid, models.EntityTypeTask, &tid, linkedTask.Title,
					"status_changed",
					fmt.Sprintf("Auto-moved linked task '%s' to %s from resolved bug %s", linkedTask.Title, doneSlug, bug.BugCode),
				)
			}
		}
	}

	if len(updates) > 0 {
		_ = h.db.Model(&models.Task{}).Where("id = ?", linkedTask.ID).Updates(updates).Error
	}
}

// Delete godoc
// @Summary      Delete a bug report
// @Tags         Bugs
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Bug ID"
// @Success      200  {object}  middleware.APIResponse
// @Failure      404  {object}  middleware.APIResponse
// @Router       /bugs/{id} [delete]
func (h *BugHandler) Delete(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	beforeBug, _ := h.service.GetByID(id)

	if err := h.service.Delete(id); err != nil {
		if errors.Is(err, services.ErrBugNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Bug not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete bug", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok && beforeBug != nil {
		bid := beforeBug.ID
		services.LogProjectActivity(
			h.db, beforeBug.ProjectID, uid, models.EntityTypeBug, &bid, beforeBug.BugCode,
			"deleted",
			fmt.Sprintf("deleted bug %s: %s", beforeBug.BugCode, beforeBug.Title),
		)
	}

	middleware.RespondSuccess(c, http.StatusOK, "Bug deleted successfully", gin.H{"deleted_id": id})
}

// Analyze godoc
// @Summary      AI Bug Triage & Root Cause Analyzer
// @Description  Analyzes a single bug using Ollama/LLM and returns recommended severity, root cause, and fix steps
// @Tags         Bugs
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Bug ID"
// @Success      200  {object}  middleware.APIResponse{data=models.BugAnalysisResponse}
// @Failure      404  {object}  middleware.APIResponse
// @Router       /bugs/{id}/analyze [post]
func (h *BugHandler) Analyze(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	bug, err := h.service.GetByID(id)
	if err != nil {
		if errors.Is(err, services.ErrBugNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Bug not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve bug", err.Error())
		return
	}

	analysis, err := h.aiService.AnalyzeBug(c.Request.Context(), *bug)
	if err != nil {
		middleware.RespondError(c, http.StatusBadGateway, "AI Bug analysis failed", err.Error())
		return
	}

	_ = h.service.SaveAIAnalysis(bug.ID, analysis)

	if uid, ok := optionalCurrentUserID(c); ok {
		bid := bug.ID
		services.LogProjectActivity(
			h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
			"analyzed_ai",
			fmt.Sprintf("ran AI Bug Triage on %s (Severity: %s, Priority: %s)", bug.BugCode, analysis.RecommendedSeverity, analysis.RecommendedPriority),
		)
	}

	middleware.RespondSuccess(c, http.StatusOK, "Bug analyzed successfully", analysis)
}

// ConvertToTask godoc
// @Summary      Convert a Bug into a Kanban Task
// @Description  Creates a new Task in the bug's project and links Bug.TaskID to the created Task
// @Tags         Bugs
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                             true   "Bug ID"
// @Param        request  body      models.ConvertBugToTaskRequest  false  "Optional task overrides"
// @Success      201      {object}  middleware.APIResponse{data=models.ConvertBugToTaskResponse}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /bugs/{id}/convert-to-task [post]
func (h *BugHandler) ConvertToTask(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.ConvertBugToTaskRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
			return
		}
	}

	updatedBug, createdTask, err := h.service.ConvertToTask(id, req, h.taskService)
	if err != nil {
		if errors.Is(err, services.ErrBugNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Bug not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to convert bug to task", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok {
		bid := updatedBug.ID
		services.LogProjectActivity(
			h.db, updatedBug.ProjectID, uid, models.EntityTypeBug, &bid, updatedBug.BugCode,
			"converted_to_task",
			fmt.Sprintf("converted bug %s into Kanban task '%s'", updatedBug.BugCode, createdTask.Title),
		)
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Bug converted to Kanban task successfully", models.ConvertBugToTaskResponse{
		Bug:  *updatedBug,
		Task: *createdTask,
	})
}
