package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// NotificationHandler handles HTTP requests for user notifications.
type NotificationHandler struct {
	service *services.NotificationService
}

func NewNotificationHandler(service *services.NotificationService) *NotificationHandler {
	return &NotificationHandler{service: service}
}

// List handles GET /api/v1/notifications?unread_only=false&type=...&limit=20.
func (h *NotificationHandler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	unreadOnly := strings.EqualFold(strings.TrimSpace(c.Query("unread_only")), "true")
	notifType := c.Query("type")
	limit := 20
	if rawLimit := c.Query("limit"); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	res, err := h.service.ListForUser(userID, unreadOnly, notifType, limit)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve notifications", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Notifications retrieved successfully", res)
}

// MarkRead handles PATCH /api/v1/notifications/:id/read.
func (h *NotificationHandler) MarkRead(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	notifID, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	if err := h.service.MarkAsRead(userID, notifID); err != nil {
		if errors.Is(err, services.ErrNotificationNotFound) {
			middleware.RespondError(c, http.StatusNotFound, "Notification not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to mark notification as read", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Notification marked as read", gin.H{"id": notifID})
}

// MarkAllRead handles POST /api/v1/notifications/read-all.
func (h *NotificationHandler) MarkAllRead(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	updatedCount, err := h.service.MarkAllAsRead(userID)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to mark all notifications as read", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "All notifications marked as read", gin.H{"updated_count": updatedCount})
}
