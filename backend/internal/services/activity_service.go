package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var (
	ErrCommentNotFound   = errors.New("comment not found")
	ErrCommentForbidden  = errors.New("you do not have permission to modify this comment")
	ErrEntityNotFound    = errors.New("target task or bug not found in this project")
)

// LogProjectActivity inserts a human-readable audit log entry for a project action.
func LogProjectActivity(
	db *gorm.DB,
	projectID uint,
	userID uint,
	entityType string,
	entityID *uint,
	entityCode string,
	action string,
	description string,
) {
	if db == nil || projectID == 0 || userID == 0 || strings.TrimSpace(description) == "" {
		return
	}
	entry := models.ActivityLog{
		ProjectID:   projectID,
		UserID:      userID,
		EntityType:  strings.TrimSpace(entityType),
		EntityID:    entityID,
		EntityCode:  truncateStr(strings.TrimSpace(entityCode), 115),
		Action:      strings.TrimSpace(action),
		Description: strings.TrimSpace(description),
	}
	_ = db.Create(&entry).Error
}

// ActivityService queries project-wide and entity-scoped activity logs.
type ActivityService struct {
	db *gorm.DB
}

func NewActivityService(db *gorm.DB) *ActivityService {
	return &ActivityService{db: db}
}

// List returns recent activity logs for a project, optionally filtered by entity_type and entity_id.
func (s *ActivityService) List(projectID uint, entityType string, entityID uint, limit int) ([]models.ActivityLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := s.db.Preload("User").Where("project_id = ?", projectID)
	if cleanType := strings.ToLower(strings.TrimSpace(entityType)); cleanType != "" {
		query = query.Where("entity_type = ?", cleanType)
	}
	if entityID > 0 {
		query = query.Where("entity_id = ?", entityID)
	}

	logs := make([]models.ActivityLog, 0)
	if err := query.Order("created_at DESC, id DESC").Limit(limit).Find(&logs).Error; err != nil {
		return nil, err
	}
	return logs, nil
}

// CommentService manages Task and Bug discussion comments with @mentions.
type CommentService struct {
	db       *gorm.DB
	notifSvc *NotificationService
}

func NewCommentService(db *gorm.DB, notifSvc *NotificationService) *CommentService {
	return &CommentService{db: db, notifSvc: notifSvc}
}

// List returns comments for a specific Task or Bug in chronological order (created_at ASC).
func (s *CommentService) List(projectID uint, entityType string, entityID uint) ([]models.CommentInfo, error) {
	normType, ok := models.NormalizeCommentEntityType(entityType)
	if !ok {
		return nil, fmt.Errorf("%w: entity_type must be 'task' or 'bug'", ErrValidation)
	}
	if entityID == 0 {
		return nil, fmt.Errorf("%w: entity_id is required", ErrValidation)
	}

	var comments []models.Comment
	if err := s.db.Preload("User").
		Where("project_id = ? AND entity_type = ? AND entity_id = ?", projectID, normType, entityID).
		Order("created_at ASC, id ASC").
		Find(&comments).Error; err != nil {
		return nil, err
	}

	roleMap := s.loadWorkspaceRoleMap(projectID)
	out := make([]models.CommentInfo, 0, len(comments))
	for _, c := range comments {
		out = append(out, toCommentInfo(c, roleMap))
	}
	return out, nil
}

// Create validates the target entity, extracts @mentions, saves the comment, and logs activity.
func (s *CommentService) Create(projectID, userID uint, req models.CreateCommentRequest) (*models.CommentInfo, error) {
	normType, ok := models.NormalizeCommentEntityType(req.EntityType)
	if !ok {
		return nil, fmt.Errorf("%w: entity_type must be 'task' or 'bug'", ErrValidation)
	}
	if req.EntityID == 0 {
		return nil, fmt.Errorf("%w: entity_id is required", ErrValidation)
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, fmt.Errorf("%w: comment content cannot be empty", ErrValidation)
	}

	entityCode, err := s.verifyEntityAndGetCode(projectID, normType, req.EntityID)
	if err != nil {
		return nil, err
	}

	mentionedIDs := s.extractMentionedUserIDs(projectID, content, req.MentionedUserIDs)
	mentionJSON, _ := json.Marshal(mentionedIDs)

	comment := models.Comment{
		ProjectID:        projectID,
		EntityType:       normType,
		EntityID:         req.EntityID,
		UserID:           userID,
		Content:          content,
		MentionedUserIDs: string(mentionJSON),
	}
	if err := s.db.Create(&comment).Error; err != nil {
		return nil, err
	}
	_ = s.db.Preload("User").First(&comment, comment.ID).Error

	eid := req.EntityID
	LogProjectActivity(
		s.db,
		projectID,
		userID,
		normType,
		&eid,
		entityCode,
		"commented",
		fmt.Sprintf("commented on %s '%s'", normType, entityCode),
	)

	if s.notifSvc != nil && len(mentionedIDs) > 0 {
		s.notifSvc.CreateMentionNotifications(
			projectID,
			userID,
			normType,
			req.EntityID,
			entityCode,
			content,
			mentionedIDs,
		)
	}

	roleMap := s.loadWorkspaceRoleMap(projectID)
	info := toCommentInfo(comment, roleMap)
	return &info, nil
}

// Update edits a comment if the caller is the author or a workspace owner/admin.
func (s *CommentService) Update(projectID, commentID, userID uint, workspaceRole string, req models.UpdateCommentRequest) (*models.CommentInfo, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, fmt.Errorf("%w: comment content cannot be empty", ErrValidation)
	}

	var comment models.Comment
	if err := s.db.Where("id = ? AND project_id = ?", commentID, projectID).First(&comment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCommentNotFound
		}
		return nil, err
	}

	if !canModifyComment(comment.UserID, userID, workspaceRole) {
		return nil, ErrCommentForbidden
	}

	mentionedIDs := s.extractMentionedUserIDs(projectID, content, req.MentionedUserIDs)
	mentionJSON, _ := json.Marshal(mentionedIDs)

	comment.Content = content
	comment.MentionedUserIDs = string(mentionJSON)
	if err := s.db.Save(&comment).Error; err != nil {
		return nil, err
	}
	_ = s.db.Preload("User").First(&comment, comment.ID).Error

	roleMap := s.loadWorkspaceRoleMap(projectID)
	info := toCommentInfo(comment, roleMap)
	return &info, nil
}

// Delete removes a comment if the caller is the author or a workspace owner/admin.
func (s *CommentService) Delete(projectID, commentID, userID uint, workspaceRole string) error {
	var comment models.Comment
	if err := s.db.Where("id = ? AND project_id = ?", commentID, projectID).First(&comment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCommentNotFound
		}
		return err
	}

	if !canModifyComment(comment.UserID, userID, workspaceRole) {
		return ErrCommentForbidden
	}

	return s.db.Delete(&comment).Error
}

func canModifyComment(authorID, callerID uint, workspaceRole string) bool {
	if authorID == callerID {
		return true
	}
	cleanRole := strings.ToLower(strings.TrimSpace(workspaceRole))
	return cleanRole == models.WorkspaceRoleOwner || cleanRole == models.WorkspaceRoleAdmin
}

func (s *CommentService) verifyEntityAndGetCode(projectID uint, entityType string, entityID uint) (string, error) {
	if entityType == models.EntityTypeTask {
		var t models.Task
		if err := s.db.Select("id, title").Where("id = ? AND project_id = ?", entityID, projectID).First(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "", ErrEntityNotFound
			}
			return "", err
		}
		return t.Title, nil
	}

	var b models.Bug
	if err := s.db.Select("id, bug_code, title").Where("id = ? AND project_id = ?", entityID, projectID).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrEntityNotFound
		}
		return "", err
	}
	if b.BugCode != "" {
		return b.BugCode, nil
	}
	return b.Title, nil
}

func (s *CommentService) extractMentionedUserIDs(projectID uint, content string, explicit []uint) []uint {
	seen := make(map[uint]bool)
	out := make([]uint, 0)
	for _, id := range explicit {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}

	if strings.Contains(content, "@") {
		var proj models.Project
		if err := s.db.Select("workspace_id").First(&proj, projectID).Error; err == nil {
			var members []models.WorkspaceMember
			if err := s.db.Preload("User").Where("workspace_id = ?", proj.WorkspaceID).Find(&members).Error; err == nil {
				lowerContent := strings.ToLower(content)
				for _, m := range members {
					if m.User == nil || seen[m.UserID] {
						continue
					}
					mentionTag := "@" + strings.ToLower(strings.TrimSpace(m.User.Name))
					if mentionTag != "@" && strings.Contains(lowerContent, mentionTag) {
						seen[m.UserID] = true
						out = append(out, m.UserID)
					}
				}
			}
		}
	}
	return out
}

func (s *CommentService) loadWorkspaceRoleMap(projectID uint) map[uint]string {
	roleMap := make(map[uint]string)
	var proj models.Project
	if err := s.db.Select("workspace_id").First(&proj, projectID).Error; err != nil {
		return roleMap
	}
	var members []models.WorkspaceMember
	if err := s.db.Where("workspace_id = ?", proj.WorkspaceID).Find(&members).Error; err == nil {
		for _, m := range members {
			roleMap[m.UserID] = m.Role
		}
	}
	return roleMap
}

func toCommentInfo(c models.Comment, roleMap map[uint]string) models.CommentInfo {
	name, email := "Unknown", ""
	if c.User != nil {
		name = c.User.Name
		email = c.User.Email
	}
	var mentionIDs []uint
	if strings.TrimSpace(c.MentionedUserIDs) != "" {
		_ = json.Unmarshal([]byte(c.MentionedUserIDs), &mentionIDs)
	}
	if mentionIDs == nil {
		mentionIDs = []uint{}
	}
	role := roleMap[c.UserID]
	if role == "" {
		role = models.WorkspaceRoleMember
	}
	return models.CommentInfo{
		ID:               c.ID,
		ProjectID:        c.ProjectID,
		EntityType:       c.EntityType,
		EntityID:         c.EntityID,
		UserID:           c.UserID,
		UserName:         name,
		UserEmail:        email,
		WorkspaceRole:    role,
		Content:          c.Content,
		MentionedUserIDs: mentionIDs,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
}
