package handlers

import (
	"errors"
	"net/http"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// AuthHandler handles user registration, login, profile, and user directory endpoints.
type AuthHandler struct {
	service *services.AuthService
}

func NewAuthHandler(service *services.AuthService) *AuthHandler {
	return &AuthHandler{service: service}
}

// Register godoc
// @Summary      Register a new developer account
// @Description  Creates a new user account and returns a signed JWT token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      models.RegisterRequest  true  "Registration payload"
// @Success      201      {object}  middleware.APIResponse{data=models.AuthResponse}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      409      {object}  middleware.APIResponse
// @Router       /auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	resp, err := h.service.Register(req)
	if err != nil {
		if errors.Is(err, services.ErrEmailTaken) {
			middleware.RespondError(c, http.StatusConflict, "Email already registered", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Registration failed", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusCreated, "Account registered successfully", resp)
}

// Login godoc
// @Summary      Sign in to DevFlow AI
// @Description  Authenticates credentials and returns a JWT Bearer token + user profile
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      models.LoginRequest  true  "Login credentials"
// @Success      200      {object}  middleware.APIResponse{data=models.AuthResponse}
// @Failure      400      {object}  middleware.APIResponse
// @Failure      401      {object}  middleware.APIResponse
// @Router       /auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	resp, err := h.service.Login(req)
	if err != nil {
		if errors.Is(err, services.ErrInvalidCredentials) {
			middleware.RespondError(c, http.StatusUnauthorized, "Authentication failed", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Login failed", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Signed in successfully", resp)
}

// Me godoc
// @Summary      Get current authenticated user profile
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  middleware.APIResponse{data=models.User}
// @Failure      401  {object}  middleware.APIResponse
// @Router       /auth/me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	user, err := h.service.GetMe(userID)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusUnauthorized, "User account no longer exists", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to load profile", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "User profile retrieved successfully", user)
}

// ListUsers godoc
// @Summary      List registered users
// @Description  Returns all developer accounts for assignee selection
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  middleware.APIResponse{data=[]models.User}
// @Failure      401  {object}  middleware.APIResponse
// @Router       /users [get]
func (h *AuthHandler) ListUsers(c *gin.Context) {
	users, err := h.service.ListUsers()
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to retrieve users", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Users retrieved successfully", users)
}

// SkipOnboarding handles POST /api/v1/auth/skip-onboarding.
func (h *AuthHandler) SkipOnboarding(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	ws, err := h.service.SkipOnboarding(userID)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusUnauthorized, "User account not found", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to skip onboarding", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Onboarding skipped successfully", ws)
}

// UpdateProfile handles PATCH /api/v1/auth/profile.
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	user, err := h.service.UpdateProfile(userID, req)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusUnauthorized, "User account not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to update profile", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Profile updated successfully", user)
}

// ChangePassword handles PATCH /api/v1/auth/password.
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req models.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid JSON payload", err.Error())
		return
	}

	if err := h.service.ChangePassword(userID, req); err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			middleware.RespondError(c, http.StatusUnauthorized, "User account not found", err.Error())
			return
		}
		if errors.Is(err, services.ErrInvalidCredentials) {
			middleware.RespondError(c, http.StatusBadRequest, "Password saat ini tidak sesuai", err.Error())
			return
		}
		if errors.Is(err, services.ErrValidation) {
			middleware.RespondError(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to change password", err.Error())
		return
	}

	middleware.RespondSuccess(c, http.StatusOK, "Password updated successfully", gin.H{"updated": true})
}

func currentUserID(c *gin.Context) (uint, bool) {
	val, exists := c.Get(middleware.ContextUserIDKey)
	if !exists {
		middleware.RespondError(c, http.StatusUnauthorized, "Unauthorized", "Missing authenticated user context")
		return 0, false
	}
	uid, ok := val.(uint)
	if !ok || uid == 0 {
		middleware.RespondError(c, http.StatusUnauthorized, "Unauthorized", "Invalid authenticated user context")
		return 0, false
	}
	return uid, true
}
