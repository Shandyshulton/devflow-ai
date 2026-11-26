package services

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailTaken         = errors.New("email is already registered")
	ErrUserNotFound       = errors.New("user not found")
)

// AuthService manages user registration, authentication, and profile retrieval.
type AuthService struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewAuthService(db *gorm.DB, cfg *config.Config) *AuthService {
	return &AuthService{db: db, cfg: cfg}
}

// Register creates a new developer account and returns a JWT token + User profile.
func (s *AuthService) Register(req models.RegisterRequest) (*models.AuthResponse, error) {
	name := strings.TrimSpace(req.Name)
	if len(name) < 2 {
		return nil, fmt.Errorf("%w: name must be at least 2 characters", ErrValidation)
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, fmt.Errorf("%w: valid email address is required", ErrValidation)
	}

	if len(req.Password) < 6 {
		return nil, fmt.Errorf("%w: password must be at least 6 characters", ErrValidation)
	}

	var existing int64
	if err := s.db.Model(&models.User{}).Where("LOWER(email) = ?", email).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, ErrEmailTaken
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := models.User{
		Name:                   name,
		Email:                  email,
		PasswordHash:           string(hash),
		Role:                   models.UserRoleDeveloper,
		AvatarColor:            "#4F46E5",
		EmailNotifications:     true,
		HasCompletedOnboarding: false,
	}

	if err := s.db.Create(&user).Error; err != nil {
		return nil, err
	}

	token, err := middleware.GenerateJWT(user, s.cfg.JWTSecret, s.cfg.JWTExpiryHours)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{
		Token: token,
		User:  user,
	}, nil
}

// SkipOnboarding marks HasCompletedOnboarding=true and creates a standard empty workspace if none exists.
func (s *AuthService) SkipOnboarding(userID uint) (*models.WorkspaceWithRole, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	var existingMember models.WorkspaceMember
	if err := s.db.Preload("Workspace").Where("user_id = ?", userID).Order("workspace_id ASC").First(&existingMember).Error; err == nil && existingMember.Workspace != nil {
		_ = s.db.Model(&user).Update("has_completed_onboarding", true).Error
		return &models.WorkspaceWithRole{
			ID:              existingMember.Workspace.ID,
			Name:            existingMember.Workspace.Name,
			Description:     existingMember.Workspace.Description,
			OwnerID:         existingMember.Workspace.OwnerID,
			Visibility:      normalizeVisOrDefault(existingMember.Workspace.Visibility),
			InviteCode:      existingMember.Workspace.InviteCode,
			CurrentUserRole: existingMember.Role,
			CreatedAt:       existingMember.Workspace.CreatedAt,
			UpdatedAt:       existingMember.Workspace.UpdatedAt,
		}, nil
	}

	var ws models.Workspace
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Update("has_completed_onboarding", true).Error; err != nil {
			return err
		}
		ws = models.Workspace{
			Name:        fmt.Sprintf("%s's Workspace", user.Name),
			Description: "Personal developer workspace",
			OwnerID:     user.ID,
			Visibility:  models.WorkspaceVisibilityPrivate,
			InviteCode:  models.GenerateRandomHexCode(12),
		}
		if err := tx.Create(&ws).Error; err != nil {
			return err
		}
		return tx.Create(&models.WorkspaceMember{
			WorkspaceID: ws.ID,
			UserID:      user.ID,
			Role:        models.WorkspaceRoleOwner,
			JoinedAt:    time.Now().UTC(),
		}).Error
	})
	if err != nil {
		return nil, err
	}

	return &models.WorkspaceWithRole{
		ID:              ws.ID,
		Name:            ws.Name,
		Description:     ws.Description,
		OwnerID:         ws.OwnerID,
		Visibility:      ws.Visibility,
		InviteCode:      ws.InviteCode,
		CurrentUserRole: models.WorkspaceRoleOwner,
		CreatedAt:       ws.CreatedAt,
		UpdatedAt:       ws.UpdatedAt,
	}, nil
}

// Login authenticates user credentials and issues a signed JWT token.
func (s *AuthService) Login(req models.LoginRequest) (*models.AuthResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		return nil, fmt.Errorf("%w: email and password are required", ErrValidation)
	}

	var user models.User
	if err := s.db.Where("LOWER(email) = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := middleware.GenerateJWT(user, s.cfg.JWTSecret, s.cfg.JWTExpiryHours)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{
		Token: token,
		User:  user,
	}, nil
}

// GetMe fetches the currently authenticated user's profile.
func (s *AuthService) GetMe(userID uint) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// ListUsers returns all registered users for Assignee selection dropdowns.
func (s *AuthService) ListUsers() ([]models.User, error) {
	users := make([]models.User, 0)
	if err := s.db.Order("name ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// UpdateProfile updates the authenticated user's name, job title, avatar color, and email notification preference.
func (s *AuthService) UpdateProfile(userID uint, req models.UpdateProfileRequest) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if len(trimmed) < 2 {
			return nil, fmt.Errorf("%w: name must be at least 2 characters", ErrValidation)
		}
		user.Name = trimmed
	}

	if req.JobTitle != nil {
		user.JobTitle = strings.TrimSpace(*req.JobTitle)
	}

	if req.AvatarColor != nil {
		color := strings.TrimSpace(*req.AvatarColor)
		if color == "" {
			color = "#4F46E5"
		}
		user.AvatarColor = color
	}

	if req.EmailNotifications != nil {
		user.EmailNotifications = *req.EmailNotifications
	}

	if err := s.db.Save(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// ChangePassword verifies the current password via bcrypt and updates to a new hashed password.
func (s *AuthService) ChangePassword(userID uint, req models.ChangePasswordRequest) error {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return err
	}

	if req.CurrentPassword == "" {
		return fmt.Errorf("%w: current_password is required", ErrValidation)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		return fmt.Errorf("%w: Password saat ini tidak sesuai", ErrInvalidCredentials)
	}
	if len(req.NewPassword) < 8 {
		return fmt.Errorf("%w: new_password must be at least 8 characters", ErrValidation)
	}
	if req.NewPassword == req.CurrentPassword {
		return fmt.Errorf("%w: new_password must be different from current password", ErrValidation)
	}
	if req.NewPassword != req.ConfirmPassword {
		return fmt.Errorf("%w: confirm_password does not match new_password", ErrValidation)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.Model(&user).Update("password_hash", string(hash)).Error
}
