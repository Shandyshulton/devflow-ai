package handlers

import (
	"errors"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// AIHandler handles HTTP requests for AI Chat, Chat History, and Requirement Breakdown.
type AIHandler struct {
	service *services.AIService
}

func NewAIHandler(service *services.AIService) *AIHandler {
	return &AIHandler{service: service}
}

// Chat godoc
// @Summary      Send a message to DevFlow AI Assistant
// @Description  Persists user/assistant turns and optionally injects live project tasks & bugs
// @Tags         AI Assistant
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.AIChatRequest  true  "Chat request payload"
// @Success      200      {object}  middleware.APIResponse{data=models.AIChatResponse}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /ai/chat [post]
func (h *AIHandler) Chat(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.AIChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	resp, err := h.service.Chat(c.Request.Context(), userID, req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusBadGateway, "AI Assistant request failed", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "AI response generated successfully", resp)
}

// GetChatHistory godoc
// @Summary      Get persisted AI chat history
// @Tags         AI Assistant
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int  true  "Project ID"
// @Success      200         {object}  middleware.APIResponse{data=[]models.ChatMessage}
// @Failure      400         {object}  middleware.APIResponse
// @Router       /ai/chat/history [get]
func (h *AIHandler) GetChatHistory(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	projectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}
	if projectID == 0 {
		middleware.RespondError(c, http.StatusBadRequest, "Validation failed", "project_id query parameter is required")
		return
	}

	messages, err := h.service.GetChatHistory(projectID, userID)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve chat history", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Chat history retrieved successfully", messages)
}

// ClearChatHistory godoc
// @Summary      Clear persisted AI chat history for a project
// @Tags         AI Assistant
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int  true  "Project ID"
// @Success      200         {object}  middleware.APIResponse
// @Failure      400         {object}  middleware.APIResponse
// @Router       /ai/chat/history [delete]
func (h *AIHandler) ClearChatHistory(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	projectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}
	if projectID == 0 {
		middleware.RespondError(c, http.StatusBadRequest, "Validation failed", "project_id query parameter is required")
		return
	}

	deletedCount, err := h.service.ClearChatHistory(projectID, userID)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to clear chat history", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Chat history cleared successfully", gin.H{
		"deleted_count": deletedCount,
	})
}

// Breakdown godoc
// @Summary      Break down requirement into structured tasks
// @Tags         AI Assistant
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      models.AIBreakdownRequest  true  "Requirement payload"
// @Success      200      {object}  middleware.APIResponse{data=[]models.SuggestedTask}
// @Failure      400      {object}  middleware.APIResponse
// @Router       /ai/breakdown [post]
func (h *AIHandler) Breakdown(c *gin.Context) {
	var req models.AIBreakdownRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	tasks, modelName, isSimulated, err := h.service.Breakdown(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusBadGateway, "AI Breakdown request failed", err.Error())
		return
	}

	meta := gin.H{
		"model":        modelName,
		"is_simulated": isSimulated,
		"count":        len(tasks),
	}
	middleware.RespondSuccessWithMeta(c, http.StatusOK, "Requirement breakdown generated successfully", tasks, meta)
}

// OnboardingSetup handles POST /api/v1/ai/onboarding-setup for new users.
func (h *AIHandler) OnboardingSetup(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.OnboardingSetupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	resp, err := h.service.OnboardingSetup(c.Request.Context(), userID, req)
	if err != nil {
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusUnauthorized, "User account not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Onboarding setup failed", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "AI workspace initialized successfully", resp)
}
