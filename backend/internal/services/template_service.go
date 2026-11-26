package services

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var (
	ErrColumnNotFound   = errors.New("board column not found")
	ErrTemplateNotFound = errors.New("kanban template not found")
	nonAlphaNumRegex    = regexp.MustCompile(`[^a-z0-9]+`)
)

// TemplateService manages Kanban workflow presets and dynamic per-project BoardColumns.
type TemplateService struct {
	db *gorm.DB
}

func NewTemplateService(db *gorm.DB) *TemplateService {
	return &TemplateService{db: db}
}

// ListTemplates returns the 4 built-in Kanban board presets.
func (s *TemplateService) ListTemplates() []models.KanbanTemplate {
	return []models.KanbanTemplate{
		{
			ID:          "software-dev",
			Name:        "Software Development",
			Description: "Standard engineering workflow from backlog and code review to done.",
			Columns: []models.TemplateColumnDef{
				{Name: "Backlog", Slug: "backlog", Position: 0, IsDone: false},
				{Name: "To Do", Slug: "to-do", Position: 1, IsDone: false},
				{Name: "In Progress", Slug: "in-progress", Position: 2, IsDone: false},
				{Name: "Code Review", Slug: "code-review", Position: 3, IsDone: false},
				{Name: "Done", Slug: "done", Position: 4, IsDone: true},
			},
			Tasks: []models.TemplateTaskDef{
				{Title: "Define system architecture & API contracts", Description: "Document core domain models, REST endpoints, and sequence flows.", Status: "done", Priority: models.PriorityHigh},
				{Title: "Implement core backend services & validation", Description: "Build service layer with transaction safety and input sanitization.", Status: "code-review", Priority: models.PriorityHigh},
				{Title: "Build responsive frontend UI components", Description: "Connect React views to backend APIs with loading and error states.", Status: "in-progress", Priority: models.PriorityMedium},
				{Title: "Write automated integration tests", Description: "Cover critical user journeys and edge cases in CI.", Status: "to-do", Priority: models.PriorityMedium},
			},
		},
		{
			ID:          "bug-triage",
			Name:        "Bug Triage & Hotfix",
			Description: "Dedicated defect lifecycle from initial report through reproduction, hotfix, and QA verification.",
			Columns: []models.TemplateColumnDef{
				{Name: "Reported", Slug: "reported", Position: 0, IsDone: false},
				{Name: "Reproducing", Slug: "reproducing", Position: 1, IsDone: false},
				{Name: "Fixing", Slug: "fixing", Position: 2, IsDone: false},
				{Name: "QA Verification", Slug: "qa-verification", Position: 3, IsDone: false},
				{Name: "Resolved", Slug: "resolved", Position: 4, IsDone: true},
			},
			Tasks: []models.TemplateTaskDef{
				{Title: "Triage incoming high-severity bug reports", Description: "Assess blast radius, assign owners, and prioritize hotfix queue.", Status: "reported", Priority: models.PriorityHigh},
				{Title: "Reproduce authentication token expiry issue", Description: "Capture deterministic reproduction steps and failing test case.", Status: "reproducing", Priority: models.PriorityHigh},
				{Title: "Verify hotfix regression suite on staging", Description: "Run full QA checklist before closing resolved defects.", Status: "qa-verification", Priority: models.PriorityMedium},
			},
		},
		{
			ID:          "agile-sprint",
			Name:        "Agile Sprint",
			Description: "Iterative delivery pipeline from sprint backlog to testing, staging, and production.",
			Columns: []models.TemplateColumnDef{
				{Name: "Sprint Backlog", Slug: "sprint-backlog", Position: 0, IsDone: false},
				{Name: "In Development", Slug: "in-development", Position: 1, IsDone: false},
				{Name: "Testing", Slug: "testing", Position: 2, IsDone: false},
				{Name: "Staging", Slug: "staging", Position: 3, IsDone: false},
				{Name: "Production", Slug: "production", Position: 4, IsDone: true},
			},
			Tasks: []models.TemplateTaskDef{
				{Title: "Sprint planning & story point estimation", Description: "Lock sprint scope and assign story owners.", Status: "production", Priority: models.PriorityHigh},
				{Title: "Develop primary sprint user story", Description: "Implement backend endpoints and frontend UI for milestone #1.", Status: "in-development", Priority: models.PriorityHigh},
				{Title: "Execute E2E & API contract tests", Description: "Verify zero regressions across all integrated endpoints.", Status: "testing", Priority: models.PriorityMedium},
				{Title: "Prepare release notes & staging smoke test", Description: "Validate environment variables and database migrations on staging.", Status: "sprint-backlog", Priority: models.PriorityLow},
			},
		},
		{
			ID:          "blank",
			Name:        "Blank Board",
			Description: "Clean minimal 3-column Kanban board (To Do, In Progress, Done) with no starter tasks.",
			Columns: []models.TemplateColumnDef{
				{Name: "To Do", Slug: "to-do", Position: 0, IsDone: false},
				{Name: "In Progress", Slug: "in-progress", Position: 1, IsDone: false},
				{Name: "Done", Slug: "done", Position: 2, IsDone: true},
			},
			Tasks: []models.TemplateTaskDef{},
		},
	}
}

// GetProjectColumns returns the ordered Kanban columns for a project.
// If the project has no columns yet, it automatically creates the 3 default columns.
func (s *TemplateService) GetProjectColumns(projectID uint) ([]models.BoardColumn, error) {
	if projectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	if err := s.ensureProjectExists(projectID); err != nil {
		return nil, err
	}

	var cols []models.BoardColumn
	if err := s.db.Where("project_id = ?", projectID).Order("position ASC, id ASC").Find(&cols).Error; err != nil {
		return nil, err
	}

	if len(cols) == 0 {
		cols = defaultColumnsForProject(projectID)
		if err := s.db.Create(&cols).Error; err != nil {
			return nil, err
		}
	}

	return cols, nil
}

// ApplyTemplate replaces the project's board_columns with the chosen template's columns,
// remaps or preserves existing tasks safely, and inserts the template's starter tasks atomically.
func (s *TemplateService) ApplyTemplate(projectID uint, templateID string) (*models.ApplyTemplateResponse, error) {
	if projectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	if err := s.ensureProjectExists(projectID); err != nil {
		return nil, err
	}

	var chosen *models.KanbanTemplate
	for _, tpl := range s.ListTemplates() {
		if tpl.ID == strings.TrimSpace(templateID) {
			copyTpl := tpl
			chosen = &copyTpl
			break
		}
	}
	if chosen == nil {
		return nil, fmt.Errorf("%w: unknown template_id '%s'", ErrTemplateNotFound, templateID)
	}

	var createdCols []models.BoardColumn
	var createdTasks []models.Task

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", projectID).Delete(&models.BoardColumn{}).Error; err != nil {
			return err
		}

		createdCols = make([]models.BoardColumn, 0, len(chosen.Columns))
		validSlugs := make(map[string]bool, len(chosen.Columns))
		var firstSlug, doneSlug string

		for _, c := range chosen.Columns {
			col := models.BoardColumn{
				ProjectID: projectID,
				Name:      c.Name,
				Slug:      c.Slug,
				Position:  c.Position,
				IsDone:    c.IsDone,
			}
			createdCols = append(createdCols, col)
			validSlugs[c.Slug] = true
			if firstSlug == "" {
				firstSlug = c.Slug
			}
			if c.IsDone && doneSlug == "" {
				doneSlug = c.Slug
			}
		}

		if err := tx.Create(&createdCols).Error; err != nil {
			return err
		}

		// Remap any pre-existing tasks in this project so none are orphaned off-board
		var existingTasks []models.Task
		if err := tx.Where("project_id = ?", projectID).Find(&existingTasks).Error; err != nil {
			return err
		}
		for _, t := range existingTasks {
			norm := SlugifyColumnName(t.Status)
			if validSlugs[t.Status] {
				continue
			}
			target := firstSlug
			if validSlugs[norm] {
				target = norm
			} else if (norm == "done" || norm == "resolved" || norm == "production") && doneSlug != "" {
				target = doneSlug
			}
			if err := tx.Model(&models.Task{}).Where("id = ?", t.ID).Update("status", target).Error; err != nil {
				return err
			}
		}

		createdTasks = make([]models.Task, 0, len(chosen.Tasks))
		for _, td := range chosen.Tasks {
			createdTasks = append(createdTasks, models.Task{
				ProjectID:   projectID,
				Title:       td.Title,
				Description: td.Description,
				Status:      td.Status,
				Priority:    td.Priority,
			})
		}
		if len(createdTasks) > 0 {
			if err := tx.Create(&createdTasks).Error; err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &models.ApplyTemplateResponse{
		TemplateID: chosen.ID,
		Columns:    createdCols,
		Tasks:      createdTasks,
	}, nil
}

// CreateColumn adds a new custom Kanban column to a project.
func (s *TemplateService) CreateColumn(projectID uint, req models.CreateColumnRequest) (*models.BoardColumn, error) {
	if projectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	if err := s.ensureProjectExists(projectID); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: column name is required", ErrValidation)
	}

	// Ensure default columns exist first
	existingCols, err := s.GetProjectColumns(projectID)
	if err != nil {
		return nil, err
	}

	baseSlug := SlugifyColumnName(name)
	slug := uniqueSlug(baseSlug, existingCols)

	pos := len(existingCols)
	if req.Position != nil && *req.Position >= 0 {
		pos = *req.Position
	}

	col := models.BoardColumn{
		ProjectID: projectID,
		Name:      name,
		Slug:      slug,
		Position:  pos,
		IsDone:    req.IsDone,
	}

	if err := s.db.Create(&col).Error; err != nil {
		return nil, err
	}
	return &col, nil
}

// UpdateColumn updates a column's name, position, or is_done flag.
func (s *TemplateService) UpdateColumn(projectID, colID uint, req models.UpdateColumnRequest) (*models.BoardColumn, error) {
	var col models.BoardColumn
	if err := s.db.Where("id = ? AND project_id = ?", colID, projectID).First(&col).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrColumnNotFound
		}
		return nil, err
	}

	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: column name cannot be empty", ErrValidation)
		}
		col.Name = trimmed
	}

	if req.Position != nil {
		if *req.Position < 0 {
			return nil, fmt.Errorf("%w: position must be >= 0", ErrValidation)
		}
		col.Position = *req.Position
	}

	if req.IsDone != nil {
		col.IsDone = *req.IsDone
	}

	if err := s.db.Save(&col).Error; err != nil {
		return nil, err
	}
	return &col, nil
}

// DeleteColumn removes a custom column and safely moves any tasks in it to the first remaining column.
func (s *TemplateService) DeleteColumn(projectID, colID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var cols []models.BoardColumn
		if err := tx.Where("project_id = ?", projectID).Order("position ASC, id ASC").Find(&cols).Error; err != nil {
			return err
		}

		var target *models.BoardColumn
		var fallbackSlug string
		for i := range cols {
			if cols[i].ID == colID {
				target = &cols[i]
			} else if fallbackSlug == "" {
				fallbackSlug = cols[i].Slug
			}
		}

		if target == nil {
			return ErrColumnNotFound
		}
		if len(cols) <= 1 {
			return fmt.Errorf("%w: cannot delete the last remaining column", ErrValidation)
		}

		// Move tasks in the deleted column to the fallback column
		if err := tx.Model(&models.Task{}).
			Where("project_id = ? AND LOWER(status) = ?", projectID, strings.ToLower(target.Slug)).
			Update("status", fallbackSlug).Error; err != nil {
			return err
		}

		return tx.Delete(&models.BoardColumn{}, target.ID).Error
	})
}

func (s *TemplateService) ensureProjectExists(projectID uint) error {
	var count int64
	if err := s.db.Model(&models.Project{}).Where("id = ?", projectID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: project_id %d does not exist", ErrValidation, projectID)
	}
	return nil
}

func defaultColumnsForProject(projectID uint) []models.BoardColumn {
	return []models.BoardColumn{
		{ProjectID: projectID, Name: "To Do", Slug: "to-do", Position: 0, IsDone: false},
		{ProjectID: projectID, Name: "In Progress", Slug: "in-progress", Position: 1, IsDone: false},
		{ProjectID: projectID, Name: "Done", Slug: "done", Position: 2, IsDone: true},
	}
}

// SlugifyColumnName converts a human-readable column name into a clean URL-safe slug.
func SlugifyColumnName(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	slug := nonAlphaNumRegex.ReplaceAllString(lower, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "column"
	}
	return slug
}

func uniqueSlug(base string, existing []models.BoardColumn) string {
	used := make(map[string]bool, len(existing))
	for _, c := range existing {
		used[strings.ToLower(c.Slug)] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !used[candidate] {
			return candidate
		}
	}
	return base
}
