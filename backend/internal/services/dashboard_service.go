package services

import (
	"math"
	"strings"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

// DashboardService computes aggregated project statistics scoped optionally by project_id,
// respecting dynamic BoardColumns (is_done = true).
type DashboardService struct {
	db *gorm.DB
}

func NewDashboardService(db *gorm.DB) *DashboardService {
	return &DashboardService{db: db}
}

// GetSummary calculates real-time task/bug counts, completion percentage, and 5 latest tasks.
func (s *DashboardService) GetSummary(projectID uint) (*models.DashboardSummary, error) {
	taskQuery := s.db.Model(&models.Task{})
	if projectID > 0 {
		taskQuery = taskQuery.Where("project_id = ?", projectID)
	}

	var allTasks []models.Task
	if err := taskQuery.Find(&allTasks).Error; err != nil {
		return nil, err
	}

	// Build done-slug set from project's BoardColumns
	doneSlugs := map[string]bool{
		"done":       true,
		"resolved":   true,
		"production": true,
	}
	firstColSlugs := map[string]bool{
		"to-do":          true,
		"to do":          true,
		"backlog":        true,
		"reported":       true,
		"sprint-backlog": true,
	}

	var cols []models.BoardColumn
	colQuery := s.db.Model(&models.BoardColumn{}).Order("position ASC, id ASC")
	if projectID > 0 {
		colQuery = colQuery.Where("project_id = ?", projectID)
	}
	if err := colQuery.Find(&cols).Error; err == nil && len(cols) > 0 {
		doneSlugs = make(map[string]bool)
		firstColSlugs = make(map[string]bool)
		seenProject := make(map[uint]bool)
		for _, c := range cols {
			if c.IsDone {
				doneSlugs[strings.ToLower(c.Slug)] = true
			}
			if !seenProject[c.ProjectID] {
				seenProject[c.ProjectID] = true
				firstColSlugs[strings.ToLower(c.Slug)] = true
			}
		}
	}

	totalTasks := int64(len(allTasks))
	var completedTasks, inProgressTasks int64
	for _, t := range allTasks {
		st := strings.ToLower(strings.TrimSpace(t.Status))
		if doneSlugs[st] {
			completedTasks++
		} else if !firstColSlugs[st] || st == "in-progress" || st == "in progress" {
			inProgressTasks++
		}
	}

	bugQuery := s.db.Model(&models.Bug{}).Where("status = ?", models.BugStatusOpen)
	if projectID > 0 {
		bugQuery = bugQuery.Where("project_id = ?", projectID)
	}
	var openBugs int64
	if err := bugQuery.Count(&openBugs).Error; err != nil {
		return nil, err
	}

	completionPct := 0
	if totalTasks > 0 {
		pct := int(math.Round((float64(completedTasks) / float64(totalTasks)) * 100.0))
		if pct > 100 {
			pct = 100
		}
		completionPct = pct
	}

	recentQuery := s.db.Model(&models.Task{}).Preload("Assignee")
	if projectID > 0 {
		recentQuery = recentQuery.Where("project_id = ?", projectID)
	}
	recentTasks := make([]models.Task, 0, 5)
	if err := recentQuery.Order("created_at DESC, id DESC").Limit(5).Find(&recentTasks).Error; err != nil {
		return nil, err
	}

	return &models.DashboardSummary{
		TotalTasks:           totalTasks,
		CompletedTasks:       completedTasks,
		InProgressTasks:      inProgressTasks,
		OpenBugs:             openBugs,
		CompletionPercentage: completionPct,
		RecentTasks:          recentTasks,
	}, nil
}
