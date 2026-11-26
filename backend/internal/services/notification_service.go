package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var ErrNotificationNotFound = errors.New("notification not found")

// NotificationService manages in-app notifications and async mention emails.
type NotificationService struct {
	db       *gorm.DB
	cfg      *config.Config
	emailSvc *EmailService
}

func NewNotificationService(db *gorm.DB, cfg *config.Config, emailSvc *EmailService) *NotificationService {
	return &NotificationService{db: db, cfg: cfg, emailSvc: emailSvc}
}

func (s *NotificationService) frontendURL() string {
	if s.cfg != nil && strings.TrimSpace(s.cfg.AppFrontendURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.cfg.AppFrontendURL), "/")
	}
	return "http://localhost:5173"
}

// ListForUser returns notifications for userID along with total unread_count.
func (s *NotificationService) ListForUser(userID uint, unreadOnly bool, notifType string, limit int) (*models.NotificationListResponse, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	var unreadCount int64
	if err := s.db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Count(&unreadCount).Error; err != nil {
		return nil, err
	}

	query := s.db.Preload("Actor").Where("user_id = ?", userID)
	if unreadOnly {
		query = query.Where("is_read = ?", false)
	}
	if cleanType := strings.ToLower(strings.TrimSpace(notifType)); cleanType != "" {
		query = query.Where("type = ?", cleanType)
	}

	items := make([]models.Notification, 0)
	if err := query.Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error; err != nil {
		return nil, err
	}

	return &models.NotificationListResponse{
		Notifications: items,
		UnreadCount:   unreadCount,
	}, nil
}

// MarkAsRead marks a single notification owned by userID as read.
func (s *NotificationService) MarkAsRead(userID, notifID uint) error {
	res := s.db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", notifID, userID).
		Update("is_read", true)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotificationNotFound
	}
	return nil
}

// MarkAllAsRead marks all unread notifications for userID as read.
func (s *NotificationService) MarkAllAsRead(userID uint) (int64, error) {
	res := s.db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Update("is_read", true)
	return res.RowsAffected, res.Error
}

// CreateMentionNotifications stores in-app notifications, logs explicit mention activity,
// and dispatches async HTML emails for each mentioned user (excluding the actor).
func (s *NotificationService) CreateMentionNotifications(
	projectID uint,
	actorID uint,
	entityType string,
	entityID uint,
	entityCode string,
	commentContent string,
	mentionedUserIDs []uint,
) {
	if len(mentionedUserIDs) == 0 {
		return
	}

	var project models.Project
	if err := s.db.Select("id, workspace_id, name").First(&project, projectID).Error; err != nil {
		return
	}
	var actor models.User
	if err := s.db.Select("id, name, email").First(&actor, actorID).Error; err != nil {
		return
	}

	snippet := truncateStr(strings.TrimSpace(commentContent), 140)
	targetURL := fmt.Sprintf("%s/?project_id=%d&entity_type=%s&entity_id=%d",
		s.frontendURL(), projectID, entityType, entityID)

	for _, recipientID := range mentionedUserIDs {
		if recipientID == 0 || recipientID == actorID {
			continue
		}

		var recipient models.User
		if err := s.db.Select("id, name, email, email_notifications").First(&recipient, recipientID).Error; err != nil {
			continue
		}

		title := fmt.Sprintf("%s mentioned you in %s", actor.Name, entityCode)
		notif := models.Notification{
			UserID:      recipient.ID,
			ActorID:     actor.ID,
			WorkspaceID: project.WorkspaceID,
			ProjectID:   project.ID,
			EntityType:  entityType,
			EntityID:    entityID,
			EntityCode:  truncateStr(entityCode, 115),
			Type:        models.NotificationTypeMention,
			Title:       truncateStr(title, 250),
			Snippet:     snippet,
			IsRead:      false,
		}
		_ = s.db.Create(&notif).Error

		eid := entityID
		LogProjectActivity(
			s.db,
			project.ID,
			actor.ID,
			entityType,
			&eid,
			entityCode,
			"mentioned",
			fmt.Sprintf("mentioned @%s in comment on %s '%s'", recipient.Name, entityType, entityCode),
		)

		if recipient.EmailNotifications && s.emailSvc != nil && strings.TrimSpace(recipient.Email) != "" {
			emailSvc := s.emailSvc
			toEmail := recipient.Email
			actorName := actor.Name
			projName := project.Name
			go func() {
				_ = emailSvc.SendMentionNotification(
					toEmail, actorName, projName, entityType, entityCode, snippet, targetURL,
				)
			}()
		}
	}
}

// CreateAssignedNotification records an in-app notification when a Task or Bug is assigned to another user.
func (s *NotificationService) CreateAssignedNotification(
	projectID uint,
	actorID uint,
	recipientID uint,
	entityType string,
	entityID uint,
	entityCode string,
	entityTitle string,
) {
	if recipientID == 0 || recipientID == actorID {
		return
	}

	var project models.Project
	if err := s.db.Select("id, workspace_id").First(&project, projectID).Error; err != nil {
		return
	}
	var actor models.User
	if err := s.db.Select("id, name").First(&actor, actorID).Error; err != nil {
		return
	}

	title := fmt.Sprintf("%s assigned %s '%s' to you", actor.Name, entityType, entityCode)
	notif := models.Notification{
		UserID:      recipientID,
		ActorID:     actorID,
		WorkspaceID: project.WorkspaceID,
		ProjectID:   project.ID,
		EntityType:  entityType,
		EntityID:    entityID,
		EntityCode:  truncateStr(entityCode, 115),
		Type:        models.NotificationTypeAssigned,
		Title:       truncateStr(title, 250),
		Snippet:     truncateStr(entityTitle, 140),
		IsRead:      false,
	}
	_ = s.db.Create(&notif).Error
}
