package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// TaskHandler handles HTTP requests for Task Management.
type TaskHandler struct {
	service  *services.TaskService
	db       *gorm.DB
	notifSvc *services.NotificationService
}

func NewTaskHandler(service *services.TaskService, db *gorm.DB, notifSvc *services.NotificationService) *TaskHandler {
	return &TaskHandler{service: service, db: db, notifSvc: notifSvc}
}

// List godoc
// @Summary      List tasks
// @Tags         Tasks
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int     false  "Project ID"
// @Param        status      query     string  false  "Status filter (To Do, In Progress, Done)"
// @Param        priority    query     string  false  "Priority filter (High, Medium, Low)"
// @Success      200         {object}  middleware.APIResponse{data=[]models.Task}
// @Failure      400         {object}  middleware.APIResponse
// @Router       /tasks [get]
func (h *TaskHandler) List(c *gin.Context) {
	projectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}
	status := c.Query("status")
	priority := c.Query("priority")

	tasks, err := h.service.List(projectID, status, priority)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Invalid filter parameter", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve tasks", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Tasks retrieved successfully", tasks)
}

// GetByID godoc
// @Summary      Get task by ID
// @Tags         Tasks
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Task ID"
// @Success      200  {object}  middleware.APIResponse{data=models.Task}
// @Failure      404  {object}  middleware.APIResponse
// @Router       /tasks/{id} [get]
func (h *TaskHandler) GetByID(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	task, err := h.service.GetByID(id)
	if err != nil {
		if errors.Is(err, services.ErrTaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Task not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve task", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Task retrieved successfully", task)
}

// Create godoc
// @Summary      Create a new task
// @Tags         Tasks
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.CreateTaskRequest  true  "Task payload"
// @Success      201      {object}  middleware.APIResponse{data=models.Task}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /tasks [post]
func (h *TaskHandler) Create(c *gin.Context) {
	var req models.CreateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	task, err := h.service.Create(req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create task", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok {
		tid := task.ID
		services.LogProjectActivity(
			h.db,
			task.ProjectID,
			uid,
			models.EntityTypeTask,
			&tid,
			task.Title,
			"created",
			fmt.Sprintf("created task '%s' in %s", task.Title, task.Status),
		)
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Task created successfully", task)
}

// BulkCreate godoc
// @Summary      Bulk create tasks (e.g. from AI Breakdown)
// @Tags         Tasks
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int                           false  "Default Project ID"
// @Param        request     body      models.BulkCreateTaskRequest  true   "Bulk tasks payload"
// @Success      201         {object}  middleware.APIResponse{data=[]models.Task}
// @Failure      400         {object}  middleware.APIResponse
// @Router       /tasks/bulk [post]
func (h *TaskHandler) BulkCreate(c *gin.Context) {
	queryProjectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}

	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Failed to read request body", err.Error())
		return
	}

	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 {
		middleware.RespondError(c, http.StatusBadRequest, "Empty request body", "Provide {\"project_id\": ..., \"tasks\": [...]}")
		return
	}

	defaultProjectID := queryProjectID
	var items []models.CreateTaskRequest
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON array payload", err.Error())
			return
		}
	} else {
		var wrapper models.BulkCreateTaskRequest
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON object payload", err.Error())
			return
		}
		if wrapper.ProjectID > 0 {
			defaultProjectID = wrapper.ProjectID
		}
		items = wrapper.Tasks
	}

	created, err := h.service.BulkCreate(defaultProjectID, items)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to bulk create tasks", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok && len(created) > 0 {
		services.LogProjectActivity(
			h.db,
			created[0].ProjectID,
			uid,
			models.EntityTypeAI,
			nil,
			"AI Breakdown",
			"breakdown_ai",
			fmt.Sprintf("imported %d tasks from AI Requirement Breakdown", len(created)),
		)
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Tasks created successfully", created)
}

// Update godoc
// @Summary      Update task (partial / inline)
// @Tags         Tasks
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                       true  "Task ID"
// @Param        request  body      models.UpdateTaskRequest  true  "Fields to update"
// @Success      200      {object}  middleware.APIResponse{data=models.Task}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      404      {object}  middleware.APIResponse
// @Router       /tasks/{id} [patch]
func (h *TaskHandler) Update(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req models.UpdateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	beforeTask, _ := h.service.GetByID(id)

	task, err := h.service.Update(id, req)
	if err != nil {
		if errors.Is(err, services.ErrTaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Task not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update task", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok && beforeTask != nil {
		tid := task.ID
		if req.Status != nil && beforeTask.Status != task.Status {
			services.LogProjectActivity(
				h.db, task.ProjectID, uid, models.EntityTypeTask, &tid, task.Title,
				"status_changed",
				fmt.Sprintf("moved task '%s' from %s to %s", task.Title, beforeTask.Status, task.Status),
			)
		}
		if req.Priority != nil && beforeTask.Priority != task.Priority {
			services.LogProjectActivity(
				h.db, task.ProjectID, uid, models.EntityTypeTask, &tid, task.Title,
				"priority_changed",
				fmt.Sprintf("changed priority of task '%s' from %s to %s", task.Title, beforeTask.Priority, task.Priority),
			)
		}
		if req.AssigneeID.Set && !uintPtrEqual(beforeTask.AssigneeID, task.AssigneeID) {
			assigneeName := "Unassigned"
			if task.Assignee != nil && task.Assignee.Name != "" {
				assigneeName = task.Assignee.Name
			}
			services.LogProjectActivity(
				h.db, task.ProjectID, uid, models.EntityTypeTask, &tid, task.Title,
				"assigned",
				fmt.Sprintf("assigned task '%s' to %s", task.Title, assigneeName),
			)
			if h.notifSvc != nil && task.AssigneeID != nil {
				h.notifSvc.CreateAssignedNotification(
					task.ProjectID, uid, *task.AssigneeID,
					models.EntityTypeTask, task.ID, task.Title, task.Title,
				)
			}
		}
		if req.DueDate.Set && !timePtrEqual(beforeTask.DueDate, task.DueDate) {
			desc := fmt.Sprintf("cleared due date on task '%s'", task.Title)
			if task.DueDate != nil {
				desc = fmt.Sprintf("set due date of task '%s' to %s", task.Title, task.DueDate.Format("2006-01-02"))
			}
			services.LogProjectActivity(
				h.db, task.ProjectID, uid, models.EntityTypeTask, &tid, task.Title,
				"due_date_changed", desc,
			)
		}
	}

	h.syncLinkedBugsFromTask(c, task, req)

	middleware.RespondSuccess(c, http.StatusOK, "Task updated successfully", task)
}

func (h *TaskHandler) syncLinkedBugsFromTask(c *gin.Context, task *models.Task, req models.UpdateTaskRequest) {
	if h.db == nil || task == nil {
		return
	}
	var linkedBugs []models.Bug
	if err := h.db.Where("task_id = ?", task.ID).Find(&linkedBugs).Error; err != nil || len(linkedBugs) == 0 {
		return
	}

	uid, hasUID := optionalCurrentUserID(c)
	targetBugStatus := h.mapTaskStatusToBugStatus(task.ProjectID, task.Status)

	for _, bug := range linkedBugs {
		updates := map[string]interface{}{}
		if req.AssigneeID.Set && !uintPtrEqual(bug.AssigneeID, task.AssigneeID) {
			updates["assignee_id"] = task.AssigneeID
			if hasUID && task.AssigneeID != nil && h.notifSvc != nil {
				h.notifSvc.CreateAssignedNotification(
					bug.ProjectID, uid, *task.AssigneeID,
					models.EntityTypeBug, bug.ID, bug.BugCode, bug.Title,
				)
			}
		}
		if req.Status != nil && targetBugStatus != "" && !strings.EqualFold(targetBugStatus, bug.Status) {
			updates["status"] = targetBugStatus
			if hasUID {
				bid := bug.ID
				services.LogProjectActivity(
					h.db, bug.ProjectID, uid, models.EntityTypeBug, &bid, bug.BugCode,
					"status_changed",
					fmt.Sprintf("Auto-updated %s status to %s from linked task '%s'", bug.BugCode, targetBugStatus, task.Title),
				)
			}
		}
		if len(updates) > 0 {
			_ = h.db.Model(&models.Bug{}).Where("id = ?", bug.ID).Updates(updates).Error
		}
	}
}

func (h *TaskHandler) mapTaskStatusToBugStatus(projectID uint, taskStatus string) string {
	clean := strings.ToLower(strings.TrimSpace(taskStatus))
	var col models.BoardColumn
	if err := h.db.Where("project_id = ? AND LOWER(slug) = ?", projectID, clean).First(&col).Error; err == nil {
		if col.IsDone {
			return models.BugStatusResolved
		}
	}
	switch clean {
	case "done", "completed", "resolved", "production":
		return models.BugStatusResolved
	case "todo", "to-do", "to_do", "backlog", "reported", "sprint-backlog":
		return models.BugStatusOpen
	default:
		return models.BugStatusInProgress
	}
}

// Delete godoc
// @Summary      Delete a task
// @Tags         Tasks
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "Task ID"
// @Success      200  {object}  middleware.APIResponse
// @Failure      404  {object}  middleware.APIResponse
// @Router       /tasks/{id} [delete]
func (h *TaskHandler) Delete(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	beforeTask, _ := h.service.GetByID(id)

	if err := h.service.Delete(id); err != nil {
		if errors.Is(err, services.ErrTaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Task not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete task", err.Error())
		return
	}

	if uid, ok := optionalCurrentUserID(c); ok && beforeTask != nil {
		tid := beforeTask.ID
		services.LogProjectActivity(
			h.db, beforeTask.ProjectID, uid, models.EntityTypeTask, &tid, beforeTask.Title,
			"deleted",
			fmt.Sprintf("deleted task '%s'", beforeTask.Title),
		)
	}

	middleware.RespondSuccess(c, http.StatusOK, "Task deleted successfully", gin.H{"deleted_id": id})
}

func optionalCurrentUserID(c *gin.Context) (uint, bool) {
	val, exists := c.Get(middleware.ContextUserIDKey)
	if !exists {
		return 0, false
	}
	uid, ok := val.(uint)
	return uid, ok && uid > 0
}

func uintPtrEqual(a, b *uint) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

// CreateSubtask handles POST /api/v1/tasks/:id/subtasks.
func (h *TaskHandler) CreateSubtask(c *gin.Context) {
	taskID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req models.CreateSubtaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}
	subtask, err := h.service.CreateSubtask(taskID, req)
	if err != nil {
		if errors.Is(err, services.ErrTaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Task not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to create subtask", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, "Subtask created successfully", subtask)
}

// UpdateSubtask handles PATCH /api/v1/tasks/:id/subtasks/:subtask_id.
func (h *TaskHandler) UpdateSubtask(c *gin.Context) {
	taskID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	subtaskID, ok := parseUintParam(c, "subtask_id")
	if !ok {
		return
	}
	var req models.UpdateSubtaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}
	subtask, err := h.service.UpdateSubtask(taskID, subtaskID, req)
	if err != nil {
		if errors.Is(err, services.ErrSubtaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Subtask not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update subtask", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Subtask updated successfully", subtask)
}

// DeleteSubtask handles DELETE /api/v1/tasks/:id/subtasks/:subtask_id.
func (h *TaskHandler) DeleteSubtask(c *gin.Context) {
	taskID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	subtaskID, ok := parseUintParam(c, "subtask_id")
	if !ok {
		return
	}
	if err := h.service.DeleteSubtask(taskID, subtaskID); err != nil {
		if errors.Is(err, services.ErrSubtaskNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Subtask not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to delete subtask", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Subtask deleted successfully", gin.H{"deleted_id": subtaskID})
}

// GlobalSearch handles GET /api/v1/search?q=...&workspace_id=...
func (h *TaskHandler) GlobalSearch(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	workspaceID, ok := parseOptionalUintQuery(c, "workspace_id")
	if !ok {
		return
	}
	q := c.Query("q")
	res, err := h.service.GlobalSearch(userID, workspaceID, q)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Global search failed", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Search results retrieved successfully", res)
}

func parseUintParam(c *gin.Context, param string) (uint, bool) {
	raw := c.Param(param)
	val, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || val == 0 {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid ID parameter", "ID must be a positive integer")
		return 0, false
	}
	return uint(val), true
}
