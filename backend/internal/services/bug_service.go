package services

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var ErrBugNotFound = errors.New("bug not found")

// BugService manages Bug reports, search/filtering, relations (Project, Task, Assignee), and BUG-XXX generation.
type BugService struct {
	db *gorm.DB
}

func NewBugService(db *gorm.DB) *BugService {
	return &BugService{db: db}
}

// BugFilter encapsulates query parameters for GET /api/v1/bugs.
type BugFilter struct {
	ProjectID uint
	Search    string
	Status    string
	Severity  string
	Priority  string
}

// List returns bugs matching project_id, search, and filter parameters with Assignee & Task preloaded.
func (s *BugService) List(f BugFilter) ([]models.Bug, error) {
	query := s.db.Model(&models.Bug{}).Preload("Assignee").Preload("Task").Preload("Task.Assignee")

	if f.ProjectID > 0 {
		query = query.Where("project_id = ?", f.ProjectID)
	}

	if q := strings.TrimSpace(f.Search); q != "" {
		pattern := "%" + strings.ToLower(q) + "%"
		query = query.Where("(LOWER(title) LIKE ? OR LOWER(bug_code) LIKE ?)", pattern, pattern)
	}

	if st := strings.TrimSpace(f.Status); st != "" && !strings.EqualFold(st, "all") {
		normalized, ok := models.NormalizeBugStatus(st)
		if !ok {
			return nil, fmt.Errorf("%w: invalid status filter '%s' (allowed: Open, In Progress, Resolved)", ErrValidation, st)
		}
		query = query.Where("status = ?", normalized)
	}

	if sev := strings.TrimSpace(f.Severity); sev != "" && !strings.EqualFold(sev, "all") {
		normalized, ok := models.NormalizeBugSeverity(sev)
		if !ok {
			return nil, fmt.Errorf("%w: invalid severity filter '%s' (allowed: Critical, High, Medium, Low)", ErrValidation, sev)
		}
		query = query.Where("severity = ?", normalized)
	}

	if pr := strings.TrimSpace(f.Priority); pr != "" && !strings.EqualFold(pr, "all") {
		normalized, ok := models.NormalizePriority(pr)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority filter '%s' (allowed: High, Medium, Low)", ErrValidation, pr)
		}
		query = query.Where("priority = ?", normalized)
	}

	bugs := make([]models.Bug, 0)
	if err := query.Order("created_at DESC, id DESC").Find(&bugs).Error; err != nil {
		return nil, err
	}
	return bugs, nil
}

// GetByID retrieves a single bug by numeric ID with Assignee and Task preloaded.
func (s *BugService) GetByID(id uint) (*models.Bug, error) {
	var bug models.Bug
	if err := s.db.Preload("Assignee").Preload("Task").Preload("Task.Assignee").First(&bug, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBugNotFound
		}
		return nil, err
	}
	return &bug, nil
}

// Create validates and inserts a new bug with an auto-generated sequential BugCode (e.g. BUG-006).
func (s *BugService) Create(req models.CreateBugRequest) (*models.Bug, error) {
	if req.ProjectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	if err := s.ensureProjectExists(req.ProjectID); err != nil {
		return nil, err
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: bug title is required", ErrValidation)
	}

	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		return nil, fmt.Errorf("%w: bug description is required", ErrValidation)
	}

	feature := strings.TrimSpace(req.RelatedFeature)
	if feature == "" {
		return nil, fmt.Errorf("%w: related_feature is required", ErrValidation)
	}

	severity, ok := models.NormalizeBugSeverity(req.Severity)
	if !ok {
		return nil, fmt.Errorf("%w: valid severity is required (Critical, High, Medium, Low)", ErrValidation)
	}

	priority := models.PriorityMedium
	if strings.TrimSpace(req.Priority) != "" {
		p, ok := models.NormalizePriority(req.Priority)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority '%s' (allowed: High, Medium, Low)", ErrValidation, req.Priority)
		}
		priority = p
	}

	status := models.BugStatusOpen
	if strings.TrimSpace(req.Status) != "" {
		st, ok := models.NormalizeBugStatus(req.Status)
		if !ok {
			return nil, fmt.Errorf("%w: invalid status '%s' (allowed: Open, In Progress, Resolved)", ErrValidation, req.Status)
		}
		status = st
	}

	var taskID *uint
	if req.TaskID != nil && *req.TaskID > 0 {
		if err := s.ensureTaskInProject(*req.TaskID, req.ProjectID); err != nil {
			return nil, err
		}
		tid := *req.TaskID
		taskID = &tid
	}

	var assigneeID *uint
	if req.AssigneeID != nil && *req.AssigneeID > 0 {
		if err := s.ensureUserExists(*req.AssigneeID); err != nil {
			return nil, err
		}
		uid := *req.AssigneeID
		assigneeID = &uid
	}

	var created models.Bug
	err := s.db.Transaction(func(tx *gorm.DB) error {
		nextCode, err := nextSequentialBugCode(tx)
		if err != nil {
			return err
		}

		created = models.Bug{
			ProjectID:        req.ProjectID,
			TaskID:           taskID,
			AssigneeID:       assigneeID,
			BugCode:          nextCode,
			Title:            title,
			Description:      desc,
			RelatedFeature:   feature,
			StepsToReproduce: strings.TrimSpace(req.StepsToReproduce),
			ExpectedResult:   strings.TrimSpace(req.ExpectedResult),
			ActualResult:     strings.TrimSpace(req.ActualResult),
			Severity:         severity,
			Priority:         priority,
			Status:           status,
		}
		return tx.Create(&created).Error
	})
	if err != nil {
		return nil, err
	}

	_ = s.db.Preload("Assignee").Preload("Task").Preload("Task.Assignee").First(&created, created.ID).Error
	return &created, nil
}

// Update applies full (PUT) or partial (PATCH) updates to an existing bug.
func (s *BugService) Update(id uint, req models.UpdateBugRequest) (*models.Bug, error) {
	var bug models.Bug
	if err := s.db.First(&bug, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBugNotFound
		}
		return nil, err
	}

	if req.Title != nil {
		trimmed := strings.TrimSpace(*req.Title)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: title cannot be empty", ErrValidation)
		}
		bug.Title = trimmed
	}

	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: description cannot be empty", ErrValidation)
		}
		bug.Description = trimmed
	}

	if req.RelatedFeature != nil {
		trimmed := strings.TrimSpace(*req.RelatedFeature)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: related_feature cannot be empty", ErrValidation)
		}
		bug.RelatedFeature = trimmed
	}

	if req.TaskID.Set {
		if req.TaskID.Value != nil {
			if err := s.ensureTaskInProject(*req.TaskID.Value, bug.ProjectID); err != nil {
				return nil, err
			}
		}
		bug.TaskID = req.TaskID.Value
		bug.Task = nil
	}

	if req.AssigneeID.Set {
		if req.AssigneeID.Value != nil {
			if err := s.ensureUserExists(*req.AssigneeID.Value); err != nil {
				return nil, err
			}
		}
		bug.AssigneeID = req.AssigneeID.Value
		bug.Assignee = nil
	}

	if req.StepsToReproduce != nil {
		bug.StepsToReproduce = strings.TrimSpace(*req.StepsToReproduce)
	}

	if req.ExpectedResult != nil {
		bug.ExpectedResult = strings.TrimSpace(*req.ExpectedResult)
	}

	if req.ActualResult != nil {
		bug.ActualResult = strings.TrimSpace(*req.ActualResult)
	}

	if req.Severity != nil {
		sev, ok := models.NormalizeBugSeverity(*req.Severity)
		if !ok {
			return nil, fmt.Errorf("%w: invalid severity '%s' (allowed: Critical, High, Medium, Low)", ErrValidation, *req.Severity)
		}
		bug.Severity = sev
	}

	if req.Priority != nil {
		pr, ok := models.NormalizePriority(*req.Priority)
		if !ok {
			return nil, fmt.Errorf("%w: invalid priority '%s' (allowed: High, Medium, Low)", ErrValidation, *req.Priority)
		}
		bug.Priority = pr
	}

	if req.Status != nil {
		st, ok := models.NormalizeBugStatus(*req.Status)
		if !ok {
			return nil, fmt.Errorf("%w: invalid status '%s' (allowed: Open, In Progress, Resolved)", ErrValidation, *req.Status)
		}
		bug.Status = st
	}

	if err := s.db.Save(&bug).Error; err != nil {
		return nil, err
	}

	_ = s.db.Preload("Assignee").Preload("Task").Preload("Task.Assignee").First(&bug, bug.ID).Error
	return &bug, nil
}

// Delete removes a bug report by ID.
func (s *BugService) Delete(id uint) error {
	res := s.db.Delete(&models.Bug{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrBugNotFound
	}
	return nil
}

// SaveAIAnalysis persists the latest AI triage analysis on the Bug record.
func (s *BugService) SaveAIAnalysis(id uint, analysis *models.BugAnalysisResponse) error {
	return s.db.Model(&models.Bug{}).Where("id = ?", id).Update("ai_analysis", analysis).Error
}

// ConvertToTask creates a Kanban Task from an existing Bug and links Bug.TaskID to the new Task.
func (s *BugService) ConvertToTask(bugID uint, req models.ConvertBugToTaskRequest, taskSvc *TaskService) (*models.Bug, *models.Task, error) {
	bug, err := s.GetByID(bugID)
	if err != nil {
		return nil, nil, err
	}

	priority := mapSeverityToPriority(bug.Severity)
	if priority == "" {
		priority = bug.Priority
	}
	if strings.TrimSpace(req.Priority) != "" {
		priority = req.Priority
	}

	assigneeID := bug.AssigneeID
	if req.AssigneeID != nil {
		assigneeID = req.AssigneeID
	}

	descBuilder := strings.Builder{}
	descBuilder.WriteString(fmt.Sprintf("Converted from %s (%s severity)\n\n%s", bug.BugCode, bug.Severity, bug.Description))
	if strings.TrimSpace(bug.StepsToReproduce) != "" {
		descBuilder.WriteString("\n\nSteps to Reproduce:\n" + bug.StepsToReproduce)
	}

	task, err := taskSvc.Create(models.CreateTaskRequest{
		ProjectID:   bug.ProjectID,
		AssigneeID:  assigneeID,
		Title:       fmt.Sprintf("[%s] Fix: %s", bug.BugCode, bug.Title),
		Description: descBuilder.String(),
		Status:      req.Status,
		Priority:    priority,
	})
	if err != nil {
		return nil, nil, err
	}

	if err := s.db.Model(&models.Bug{}).Where("id = ?", bug.ID).Update("task_id", task.ID).Error; err != nil {
		return nil, nil, err
	}

	updatedBug, err := s.GetByID(bug.ID)
	if err != nil {
		return nil, nil, err
	}
	return updatedBug, task, nil
}

func mapSeverityToPriority(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "high":
		return models.PriorityHigh
	case "medium":
		return models.PriorityMedium
	case "low":
		return models.PriorityLow
	default:
		return ""
	}
}

func (s *BugService) ensureProjectExists(projectID uint) error {
	var count int64
	if err := s.db.Model(&models.Project{}).Where("id = ?", projectID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: project_id %d does not exist", ErrValidation, projectID)
	}
	return nil
}

func (s *BugService) ensureTaskInProject(taskID, projectID uint) error {
	var task models.Task
	if err := s.db.First(&task, taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: task_id %d does not exist", ErrValidation, taskID)
		}
		return err
	}
	if task.ProjectID != projectID {
		return fmt.Errorf("%w: task_id %d belongs to a different project", ErrValidation, taskID)
	}
	return nil
}

func (s *BugService) ensureUserExists(userID uint) error {
	var count int64
	if err := s.db.Model(&models.User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: assignee user_id %d does not exist", ErrValidation, userID)
	}
	return nil
}

func nextSequentialBugCode(tx *gorm.DB) (string, error) {
	var codes []string
	if err := tx.Model(&models.Bug{}).Pluck("bug_code", &codes).Error; err != nil {
		return "", err
	}

	maxNum := 0
	for _, code := range codes {
		upper := strings.ToUpper(strings.TrimSpace(code))
		if strings.HasPrefix(upper, "BUG-") {
			numPart := strings.TrimPrefix(upper, "BUG-")
			if n, err := strconv.Atoi(numPart); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}

	return fmt.Sprintf("BUG-%03d", maxNum+1), nil
}
