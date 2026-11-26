package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var (
	ErrTaskNotFound    = errors.New("task not found")
	ErrSubtaskNotFound = errors.New("subtask not found")
	ErrValidation      = errors.New("validation error")
)

func preloadSubtasksOrdered(db *gorm.DB) *gorm.DB {
	return db.Order("position ASC, id ASC")
}

// TaskService handles Task CRUD, dynamic BoardColumn status resolution, assignee relations, and bulk creation.
type TaskService struct {
	db *gorm.DB
}

func NewTaskService(db *gorm.DB) *TaskService {
	return &TaskService{db: db}
}

// List returns tasks filtered optionally by project_id, status (slug or name), and priority.
func (s *TaskService) List(projectID uint, statusFilter, priorityFilter string) ([]models.Task, error) {
	query := s.db.Model(&models.Task{}).Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered)

	if projectID > 0 {
		query = query.Where("project_id = ?", projectID)
	}

	if st := strings.TrimSpace(statusFilter); st != "" && !strings.EqualFold(st, "all") {
		resolved := s.resolveStatusForFilter(projectID, st)
		query = query.Where("LOWER(status) = ?", strings.ToLower(resolved))
	}

	if pr := strings.TrimSpace(priorityFilter); pr != "" && !strings.EqualFold(pr, "all") {
		normalized, ok := models.NormalizePriority(pr)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority filter '%s' (allowed: High, Medium, Low)", ErrValidation, pr)
		}
		query = query.Where("priority = ?", normalized)
	}

	tasks := make([]models.Task, 0)
	if err := query.Order("created_at DESC, id DESC").Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

// GetByID retrieves a single task by ID with Assignee and Subtasks preloaded.
func (s *TaskService) GetByID(id uint) (*models.Task, error) {
	var task models.Task
	if err := s.db.Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered).First(&task, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return &task, nil
}

// Create validates and inserts a single new task.
func (s *TaskService) Create(req models.CreateTaskRequest) (*models.Task, error) {
	task, err := s.buildValidatedTask(req)
	if err != nil {
		return nil, err
	}
	if err := s.db.Create(task).Error; err != nil {
		return nil, err
	}
	_ = s.db.Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered).First(task, task.ID).Error
	return task, nil
}

// BulkCreate validates and inserts multiple tasks atomically in a transaction.
func (s *TaskService) BulkCreate(defaultProjectID uint, items []models.CreateTaskRequest) ([]models.Task, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: tasks array must contain at least one item", ErrValidation)
	}
	if len(items) > 100 {
		return nil, fmt.Errorf("%w: bulk creation is limited to 100 tasks per request", ErrValidation)
	}

	tasks := make([]models.Task, 0, len(items))
	for i, item := range items {
		if item.ProjectID == 0 {
			item.ProjectID = defaultProjectID
		}
		t, err := s.buildValidatedTask(item)
		if err != nil {
			return nil, fmt.Errorf("item[%d]: %w", i, err)
		}
		tasks = append(tasks, *t)
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(&tasks).Error
	})
	if err != nil {
		return nil, err
	}

	ids := make([]uint, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	var populated []models.Task
	if err := s.db.Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered).Where("id IN ?", ids).Order("id ASC").Find(&populated).Error; err == nil {
		return populated, nil
	}
	return tasks, nil
}

// Update applies partial updates (title, description, status, priority, assignee_id) to an existing task.
func (s *TaskService) Update(id uint, req models.UpdateTaskRequest) (*models.Task, error) {
	var task models.Task
	if err := s.db.First(&task, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}

	if req.Title != nil {
		trimmed := strings.TrimSpace(*req.Title)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: title cannot be empty", ErrValidation)
		}
		task.Title = trimmed
	}

	if req.Description != nil {
		task.Description = strings.TrimSpace(*req.Description)
	}

	if req.Status != nil {
		resolved, err := s.resolveStatusForProject(task.ProjectID, *req.Status)
		if err != nil {
			return nil, err
		}
		task.Status = resolved
	}

	if req.Priority != nil {
		normalized, ok := models.NormalizePriority(*req.Priority)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority '%s' (allowed: High, Medium, Low)", ErrValidation, *req.Priority)
		}
		task.Priority = normalized
	}

	if req.AssigneeID.Set {
		if req.AssigneeID.Value != nil {
			if err := s.ensureUserExists(*req.AssigneeID.Value); err != nil {
				return nil, err
			}
		}
		task.AssigneeID = req.AssigneeID.Value
		task.Assignee = nil
	}

	if req.DueDate.Set {
		task.DueDate = req.DueDate.Value
	}

	if err := s.db.Save(&task).Error; err != nil {
		return nil, err
	}
	_ = s.db.Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered).First(&task, task.ID).Error
	return &task, nil
}

// Delete removes a task by ID and detaches any linked bugs cleanly.
func (s *TaskService) Delete(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Bug{}).Where("task_id = ?", id).Update("task_id", nil).Error; err != nil {
			return err
		}
		res := tx.Delete(&models.Task{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrTaskNotFound
		}
		return nil
	})
}

func (s *TaskService) buildValidatedTask(req models.CreateTaskRequest) (*models.Task, error) {
	if req.ProjectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	if err := s.ensureProjectExists(req.ProjectID); err != nil {
		return nil, err
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: task title is required", ErrValidation)
	}

	status, err := s.resolveStatusForProject(req.ProjectID, req.Status)
	if err != nil {
		return nil, err
	}

	priority := models.PriorityMedium
	if strings.TrimSpace(req.Priority) != "" {
		normalized, ok := models.NormalizePriority(req.Priority)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority '%s' (allowed: High, Medium, Low)", ErrValidation, req.Priority)
		}
		priority = normalized
	}

	var assigneeID *uint
	if req.AssigneeID != nil && *req.AssigneeID > 0 {
		if err := s.ensureUserExists(*req.AssigneeID); err != nil {
			return nil, err
		}
		uid := *req.AssigneeID
		assigneeID = &uid
	}

	var dueDate *time.Time
	if req.DueDate != nil && strings.TrimSpace(*req.DueDate) != "" {
		parsed, err := models.ParseFlexibleDate(*req.DueDate)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		dueDate = parsed
	}

	return &models.Task{
		ProjectID:   req.ProjectID,
		AssigneeID:  assigneeID,
		Title:       title,
		Description: strings.TrimSpace(req.Description),
		Status:      status,
		Priority:    priority,
		DueDate:     dueDate,
	}, nil
}

// resolveStatusForProject matches a raw status string against the project's BoardColumns
// (by slug or name) and defaults to the project's first column if blank.
func (s *TaskService) resolveStatusForProject(projectID uint, rawStatus string) (string, error) {
	var cols []models.BoardColumn
	if err := s.db.Where("project_id = ?", projectID).Order("position ASC, id ASC").Find(&cols).Error; err != nil {
		return "", err
	}
	if len(cols) == 0 {
		cols = defaultColumnsForProject(projectID)
		_ = s.db.Create(&cols).Error
	}

	trimmed := strings.TrimSpace(rawStatus)
	if trimmed == "" {
		return cols[0].Slug, nil
	}

	slugCandidate := SlugifyColumnName(trimmed)
	for _, c := range cols {
		if strings.EqualFold(c.Slug, trimmed) || strings.EqualFold(c.Name, trimmed) || strings.EqualFold(c.Slug, slugCandidate) {
			return c.Slug, nil
		}
	}

	// Fallback: map standard legacy labels if columns use custom names
	if normalized, ok := models.NormalizeTaskStatus(trimmed); ok {
		normSlug := SlugifyColumnName(normalized)
		for _, c := range cols {
			if strings.EqualFold(c.Slug, normSlug) {
				return c.Slug, nil
			}
		}
	}

	return "", fmt.Errorf("%w: status '%s' does not match any column in project %d", ErrValidation, rawStatus, projectID)
}

func (s *TaskService) resolveStatusForFilter(projectID uint, rawStatus string) string {
	if projectID > 0 {
		if resolved, err := s.resolveStatusForProject(projectID, rawStatus); err == nil {
			return resolved
		}
	}
	return SlugifyColumnName(rawStatus)
}

func (s *TaskService) ensureProjectExists(projectID uint) error {
	var count int64
	if err := s.db.Model(&models.Project{}).Where("id = ?", projectID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: project_id %d does not exist", ErrValidation, projectID)
	}
	return nil
}

func (s *TaskService) ensureUserExists(userID uint) error {
	var count int64
	if err := s.db.Model(&models.User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: assignee user_id %d does not exist", ErrValidation, userID)
	}
	return nil
}

// CreateSubtask appends a new checklist item to a Task.
func (s *TaskService) CreateSubtask(taskID uint, req models.CreateSubtaskRequest) (*models.TaskSubtask, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: subtask title is required", ErrValidation)
	}

	var task models.Task
	if err := s.db.Select("id").First(&task, taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}

	var maxPos int
	_ = s.db.Model(&models.TaskSubtask{}).Where("task_id = ?", taskID).Select("COALESCE(MAX(position), -1)").Scan(&maxPos).Error

	subtask := models.TaskSubtask{
		TaskID:      taskID,
		Title:       title,
		IsCompleted: false,
		Position:    maxPos + 1,
	}
	if err := s.db.Create(&subtask).Error; err != nil {
		return nil, err
	}
	return &subtask, nil
}

// UpdateSubtask toggles completion or updates title/position on a TaskSubtask.
func (s *TaskService) UpdateSubtask(taskID, subtaskID uint, req models.UpdateSubtaskRequest) (*models.TaskSubtask, error) {
	var subtask models.TaskSubtask
	if err := s.db.Where("id = ? AND task_id = ?", subtaskID, taskID).First(&subtask).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSubtaskNotFound
		}
		return nil, err
	}

	if req.Title != nil {
		trimmed := strings.TrimSpace(*req.Title)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: subtask title cannot be empty", ErrValidation)
		}
		subtask.Title = trimmed
	}
	if req.IsCompleted != nil {
		subtask.IsCompleted = *req.IsCompleted
	}
	if req.Position != nil {
		subtask.Position = *req.Position
	}

	if err := s.db.Save(&subtask).Error; err != nil {
		return nil, err
	}
	return &subtask, nil
}

// DeleteSubtask removes a checklist item from a Task.
func (s *TaskService) DeleteSubtask(taskID, subtaskID uint) error {
	res := s.db.Where("id = ? AND task_id = ?", subtaskID, taskID).Delete(&models.TaskSubtask{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSubtaskNotFound
	}
	return nil
}

// GlobalSearch searches Projects, Tasks, and Bugs across all projects the user can access
// (respecting workspace RBAC and project_members isolation, max 8 per category).
func (s *TaskService) GlobalSearch(userID, workspaceID uint, query string) (*models.GlobalSearchResponse, error) {
	out := &models.GlobalSearchResponse{
		Projects: make([]models.SearchProjectItem, 0),
		Tasks:    make([]models.SearchTaskItem, 0),
		Bugs:     make([]models.SearchBugItem, 0),
	}

	cleanQ := strings.TrimSpace(query)
	if cleanQ == "" {
		return out, nil
	}

	projSvc := NewProjectService(s.db)
	accessibleProjects, err := projSvc.List(userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if len(accessibleProjects) == 0 {
		return out, nil
	}

	like := "%" + strings.ToLower(cleanQ) + "%"
	projMap := make(map[uint]models.Project, len(accessibleProjects))
	projIDs := make([]uint, 0, len(accessibleProjects))
	for _, p := range accessibleProjects {
		projMap[p.ID] = p
		projIDs = append(projIDs, p.ID)
		if len(out.Projects) < 8 {
			if strings.Contains(strings.ToLower(p.Name), strings.ToLower(cleanQ)) ||
				strings.Contains(strings.ToLower(p.Key), strings.ToLower(cleanQ)) {
				out.Projects = append(out.Projects, models.SearchProjectItem{
					ID:          p.ID,
					WorkspaceID: p.WorkspaceID,
					Name:        p.Name,
					Key:         p.Key,
				})
			}
		}
	}

	var tasks []models.Task
	if err := s.db.Where("project_id IN ? AND (LOWER(title) LIKE ? OR LOWER(description) LIKE ?)", projIDs, like, like).
		Order("updated_at DESC, id DESC").
		Limit(8).
		Find(&tasks).Error; err != nil {
		return nil, err
	}
	for _, t := range tasks {
		p := projMap[t.ProjectID]
		out.Tasks = append(out.Tasks, models.SearchTaskItem{
			ID:          t.ID,
			WorkspaceID: p.WorkspaceID,
			ProjectID:   t.ProjectID,
			ProjectName: p.Name,
			ProjectKey:  p.Key,
			Title:       t.Title,
			Status:      t.Status,
			Priority:    t.Priority,
		})
	}

	var bugs []models.Bug
	if err := s.db.Where("project_id IN ? AND (LOWER(bug_code) LIKE ? OR LOWER(title) LIKE ? OR LOWER(related_feature) LIKE ?)", projIDs, like, like, like).
		Order("updated_at DESC, id DESC").
		Limit(8).
		Find(&bugs).Error; err != nil {
		return nil, err
	}
	for _, b := range bugs {
		p := projMap[b.ProjectID]
		out.Bugs = append(out.Bugs, models.SearchBugItem{
			ID:          b.ID,
			WorkspaceID: p.WorkspaceID,
			ProjectID:   b.ProjectID,
			ProjectName: p.Name,
			ProjectKey:  p.Key,
			BugCode:     b.BugCode,
			Title:       b.Title,
			Status:      b.Status,
			Severity:    b.Severity,
		})
	}

	return out, nil
}
