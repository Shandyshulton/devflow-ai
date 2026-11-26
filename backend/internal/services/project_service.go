package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var (
	ErrProjectNotFound = errors.New("project not found")
	ErrProjectKeyTaken = errors.New("project key already exists")
	projectKeyRegex    = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)
)

// ProjectService manages multi-project workspaces.
type ProjectService struct {
	db *gorm.DB
}

func NewProjectService(db *gorm.DB) *ProjectService {
	return &ProjectService{db: db}
}

// List returns projects filtered by workspaceID, enforcing project-level isolation
// for member and viewer roles (owner/admin see all projects in the workspace).
func (s *ProjectService) List(userID, workspaceID uint) ([]models.Project, error) {
	query := s.db.Preload("Owner").Order("id ASC")
	if workspaceID > 0 {
		query = query.Where("workspace_id = ?", workspaceID)
		if userID > 0 {
			var member models.WorkspaceMember
			if err := s.db.Where("workspace_id = ? AND user_id = ?", workspaceID, userID).First(&member).Error; err == nil {
				if member.Role != models.WorkspaceRoleOwner && member.Role != models.WorkspaceRoleAdmin {
					query = query.Where("id IN (SELECT project_id FROM project_members WHERE user_id = ?)", userID)
				}
			}
		}
	} else if userID > 0 {
		query = query.Where(
			"workspace_id IN (SELECT workspace_id FROM workspace_members WHERE user_id = ? AND role IN ('owner','admin')) OR id IN (SELECT project_id FROM project_members WHERE user_id = ?)",
			userID, userID,
		)
	}

	projects := make([]models.Project, 0)
	if err := query.Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

// Create validates and creates a new Project within a Workspace.
func (s *ProjectService) Create(ownerID uint, req models.CreateProjectRequest) (*models.Project, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: project name is required", ErrValidation)
	}

	wsID := req.WorkspaceID
	if wsID == 0 {
		var member models.WorkspaceMember
		if err := s.db.Where("user_id = ?", ownerID).Order("workspace_id ASC").First(&member).Error; err != nil {
			return nil, fmt.Errorf("%w: workspace_id is required", ErrValidation)
		}
		wsID = member.WorkspaceID
	}

	key := strings.ToUpper(strings.TrimSpace(req.Key))
	if key == "" {
		key = deriveProjectKey(name)
	}
	if !projectKeyRegex.MatchString(key) {
		return nil, fmt.Errorf("%w: project key must be 2–10 uppercase alphanumeric characters (e.g. DFW)", ErrValidation)
	}

	var existing int64
	if err := s.db.Model(&models.Project{}).Where("UPPER(key) = ?", key).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, ErrProjectKeyTaken
	}

	project := models.Project{
		WorkspaceID: wsID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Key:         key,
		OwnerID:     ownerID,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&project).Error; err != nil {
			return err
		}
		return tx.Create(&models.ProjectMember{
			ProjectID: project.ID,
			UserID:    ownerID,
			AddedBy:   ownerID,
		}).Error
	}); err != nil {
		return nil, err
	}
	_ = s.db.Preload("Owner").First(&project, project.ID).Error
	return &project, nil
}

// Delete removes a project and its members, board columns, tasks, bugs, and chat history.
func (s *ProjectService) Delete(projectID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Where("project_id = ?", projectID).Delete(&models.ChatMessage{}).Error
		_ = tx.Where("project_id = ?", projectID).Delete(&models.Bug{}).Error
		_ = tx.Where("project_id = ?", projectID).Delete(&models.Task{}).Error
		_ = tx.Where("project_id = ?", projectID).Delete(&models.BoardColumn{}).Error
		_ = tx.Where("project_id = ?", projectID).Delete(&models.ProjectMember{}).Error
		res := tx.Delete(&models.Project{}, projectID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrProjectNotFound
		}
		return nil
	})
}

// ListMembers returns all users explicitly assigned to a project.
func (s *ProjectService) ListMembers(projectID uint) ([]models.ProjectMemberInfo, error) {
	var project models.Project
	if err := s.db.First(&project, projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}

	var pms []models.ProjectMember
	if err := s.db.Preload("User").Where("project_id = ?", projectID).Order("created_at ASC").Find(&pms).Error; err != nil {
		return nil, err
	}

	var wsMembers []models.WorkspaceMember
	_ = s.db.Where("workspace_id = ?", project.WorkspaceID).Find(&wsMembers).Error
	roleMap := make(map[uint]string, len(wsMembers))
	for _, wm := range wsMembers {
		roleMap[wm.UserID] = wm.Role
	}

	out := make([]models.ProjectMemberInfo, 0, len(pms))
	for _, pm := range pms {
		if pm.User == nil {
			continue
		}
		out = append(out, models.ProjectMemberInfo{
			ID:        pm.ID,
			ProjectID: pm.ProjectID,
			UserID:    pm.UserID,
			Name:      pm.User.Name,
			Email:     pm.User.Email,
			Role:      roleMap[pm.UserID],
			AddedBy:   pm.AddedBy,
			CreatedAt: pm.CreatedAt,
		})
	}
	return out, nil
}

// AddMember grants a workspace member access to a specific project.
func (s *ProjectService) AddMember(projectID, targetUserID, addedBy uint) (*models.ProjectMemberInfo, error) {
	if targetUserID == 0 {
		return nil, fmt.Errorf("%w: user_id is required", ErrValidation)
	}

	var project models.Project
	if err := s.db.First(&project, projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}

	var wsMember models.WorkspaceMember
	if err := s.db.Preload("User").Where("workspace_id = ? AND user_id = ?", project.WorkspaceID, targetUserID).First(&wsMember).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: user must be a member of the workspace first", ErrMemberNotFound)
		}
		return nil, err
	}

	var existing int64
	if err := s.db.Model(&models.ProjectMember{}).Where("project_id = ? AND user_id = ?", projectID, targetUserID).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, fmt.Errorf("%w: user already has access to this project", ErrValidation)
	}

	pm := models.ProjectMember{
		ProjectID: projectID,
		UserID:    targetUserID,
		AddedBy:   addedBy,
	}
	if err := s.db.Create(&pm).Error; err != nil {
		return nil, err
	}

	name, email := "", ""
	if wsMember.User != nil {
		name = wsMember.User.Name
		email = wsMember.User.Email
	}
	return &models.ProjectMemberInfo{
		ID:        pm.ID,
		ProjectID: pm.ProjectID,
		UserID:    pm.UserID,
		Name:      name,
		Email:     email,
		Role:      wsMember.Role,
		AddedBy:   pm.AddedBy,
		CreatedAt: pm.CreatedAt,
	}, nil
}

// RemoveMember revokes a user's project-level access.
func (s *ProjectService) RemoveMember(projectID, targetUserID uint) error {
	res := s.db.Where("project_id = ? AND user_id = ?", projectID, targetUserID).Delete(&models.ProjectMember{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrMemberNotFound
	}
	return nil
}

// ExportCSV generates a structured CSV report containing project summary, tasks, and bugs.
func (s *ProjectService) ExportCSV(projectID uint) ([]byte, string, error) {
	var project models.Project
	if err := s.db.First(&project, projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", ErrProjectNotFound
		}
		return nil, "", err
	}

	var cols []models.BoardColumn
	_ = s.db.Where("project_id = ?", projectID).Find(&cols).Error
	doneSlugs := map[string]bool{"done": true, "resolved": true, "production": true}
	for _, c := range cols {
		if c.IsDone {
			doneSlugs[strings.ToLower(strings.TrimSpace(c.Slug))] = true
		}
	}

	var tasks []models.Task
	if err := s.db.Preload("Assignee").Preload("Subtasks", preloadSubtasksOrdered).
		Where("project_id = ?", projectID).
		Order("id ASC").
		Find(&tasks).Error; err != nil {
		return nil, "", err
	}

	var bugs []models.Bug
	if err := s.db.Preload("Assignee").Preload("Task").
		Where("project_id = ?", projectID).
		Order("id ASC").
		Find(&bugs).Error; err != nil {
		return nil, "", err
	}

	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	doneTasks := 0
	overdueTasks := 0
	for _, t := range tasks {
		isDone := doneSlugs[strings.ToLower(strings.TrimSpace(t.Status))]
		if isDone {
			doneTasks++
		} else if t.DueDate != nil && t.DueDate.Before(today) {
			overdueTasks++
		}
	}
	completionPct := 0.0
	if len(tasks) > 0 {
		completionPct = float64(doneTasks) * 100.0 / float64(len(tasks))
	}

	openBugs := 0
	for _, b := range bugs {
		if b.Status != models.BugStatusResolved {
			openBugs++
		}
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	_ = w.Write([]string{"DevFlow AI Project Report"})
	_ = w.Write([]string{"Project Name", fmt.Sprintf("[%s] %s", project.Key, project.Name)})
	_ = w.Write([]string{"Generated At (UTC)", now.Format(time.RFC3339)})
	_ = w.Write([]string{"Total Tasks", fmt.Sprintf("%d", len(tasks))})
	_ = w.Write([]string{"Completion %", fmt.Sprintf("%.1f%%", completionPct)})
	_ = w.Write([]string{"Open Bugs", fmt.Sprintf("%d", openBugs)})
	_ = w.Write([]string{"Overdue Tasks", fmt.Sprintf("%d", overdueTasks)})
	_ = w.Write([]string{})

	_ = w.Write([]string{"TASKS"})
	_ = w.Write([]string{"ID", "Title", "Status", "Priority", "Assignee", "Due Date", "Subtasks Progress"})
	for _, t := range tasks {
		assignee := "Unassigned"
		if t.Assignee != nil && t.Assignee.Name != "" {
			assignee = t.Assignee.Name
		}
		dueStr := "-"
		if t.DueDate != nil {
			dueStr = t.DueDate.Format("2006-01-02")
		}
		subProgress := "0/0"
		if len(t.Subtasks) > 0 {
			doneSub := 0
			for _, st := range t.Subtasks {
				if st.IsCompleted {
					doneSub++
				}
			}
			subProgress = fmt.Sprintf("%d/%d", doneSub, len(t.Subtasks))
		}
		_ = w.Write([]string{
			fmt.Sprintf("%d", t.ID),
			t.Title,
			t.Status,
			t.Priority,
			assignee,
			dueStr,
			subProgress,
		})
	}
	_ = w.Write([]string{})

	_ = w.Write([]string{"BUGS"})
	_ = w.Write([]string{"Bug Code", "Title", "Severity", "Priority", "Status", "Assignee", "Linked Task"})
	for _, b := range bugs {
		assignee := "Unassigned"
		if b.Assignee != nil && b.Assignee.Name != "" {
			assignee = b.Assignee.Name
		}
		linkedTask := "-"
		if b.Task != nil && b.Task.Title != "" {
			linkedTask = b.Task.Title
		}
		_ = w.Write([]string{
			b.BugCode,
			b.Title,
			b.Severity,
			b.Priority,
			b.Status,
			assignee,
			linkedTask,
		})
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("devflow-report-%s.csv", strings.ToLower(project.Key))
	return buf.Bytes(), filename, nil
}

func deriveProjectKey(name string) string {
	words := strings.Fields(name)
	var b strings.Builder
	for _, w := range words {
		for _, r := range w {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
				break
			}
		}
		if b.Len() >= 4 {
			break
		}
	}
	res := strings.ToUpper(b.String())
	if len(res) < 2 {
		for _, r := range name {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
				if b.Len() >= 3 {
					break
				}
			}
		}
		res = strings.ToUpper(b.String())
	}
	if len(res) < 2 {
		return "PRJ"
	}
	return res
}
