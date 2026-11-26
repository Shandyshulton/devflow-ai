package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var (
	ErrWorkspaceNotFound   = errors.New("workspace not found")
	ErrWorkspacePrivate    = errors.New("this workspace is private")
	ErrMemberNotFound      = errors.New("workspace member not found")
	ErrMemberAlreadyExist  = errors.New("user is already a member of this workspace")
	ErrLastOwner           = errors.New("workspace must have at least one owner")
	ErrInvitationNotFound  = errors.New("invitation not found")
	ErrInvitationExpired   = errors.New("invitation has expired or is no longer valid")
)

// WorkspaceService manages workspaces, memberships, visibility, and email invitations.
type WorkspaceService struct {
	db       *gorm.DB
	cfg      *config.Config
	emailSvc *EmailService
}

func NewWorkspaceService(db *gorm.DB, cfg *config.Config, emailSvc *EmailService) *WorkspaceService {
	return &WorkspaceService{db: db, cfg: cfg, emailSvc: emailSvc}
}

// ListForUser returns all workspaces where userID is a member, including current_user_role.
func (s *WorkspaceService) ListForUser(userID uint) ([]models.WorkspaceWithRole, error) {
	var memberships []models.WorkspaceMember
	if err := s.db.Preload("Workspace").
		Where("user_id = ?", userID).
		Order("workspace_id ASC").
		Find(&memberships).Error; err != nil {
		return nil, err
	}

	result := make([]models.WorkspaceWithRole, 0, len(memberships))
	for _, m := range memberships {
		if m.Workspace == nil {
			continue
		}
		result = append(result, models.WorkspaceWithRole{
			ID:              m.Workspace.ID,
			Name:            m.Workspace.Name,
			Description:     m.Workspace.Description,
			OwnerID:         m.Workspace.OwnerID,
			Visibility:      normalizeVisOrDefault(m.Workspace.Visibility),
			InviteCode:      m.Workspace.InviteCode,
			CurrentUserRole: m.Role,
			CreatedAt:       m.Workspace.CreatedAt,
			UpdatedAt:       m.Workspace.UpdatedAt,
		})
	}
	return result, nil
}

// GetByIDForUser returns workspace details along with the requesting user's current_user_role.
func (s *WorkspaceService) GetByIDForUser(workspaceID, userID uint) (*models.WorkspaceWithRole, error) {
	var member models.WorkspaceMember
	if err := s.db.Preload("Workspace").
		Where("workspace_id = ? AND user_id = ?", workspaceID, userID).
		First(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWorkspaceNotFound
		}
		return nil, err
	}
	if member.Workspace == nil {
		return nil, ErrWorkspaceNotFound
	}

	return &models.WorkspaceWithRole{
		ID:              member.Workspace.ID,
		Name:            member.Workspace.Name,
		Description:     member.Workspace.Description,
		OwnerID:         member.Workspace.OwnerID,
		Visibility:      normalizeVisOrDefault(member.Workspace.Visibility),
		InviteCode:      member.Workspace.InviteCode,
		CurrentUserRole: member.Role,
		CreatedAt:       member.Workspace.CreatedAt,
		UpdatedAt:       member.Workspace.UpdatedAt,
	}, nil
}

// Create creates a new workspace and registers the creator as "owner" in workspace_members.
func (s *WorkspaceService) Create(ownerID uint, req models.CreateWorkspaceRequest) (*models.WorkspaceWithRole, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: workspace name is required", ErrValidation)
	}

	vis := models.WorkspaceVisibilityPrivate
	if strings.TrimSpace(req.Visibility) != "" {
		norm, ok := models.NormalizeWorkspaceVisibility(req.Visibility)
		if !ok {
			return nil, fmt.Errorf("%w: visibility must be private or public", ErrValidation)
		}
		vis = norm
	}

	var ws models.Workspace
	err := s.db.Transaction(func(tx *gorm.DB) error {
		ws = models.Workspace{
			Name:        name,
			Description: strings.TrimSpace(req.Description),
			OwnerID:     ownerID,
			Visibility:  vis,
			InviteCode:  models.GenerateRandomHexCode(12),
		}
		if err := tx.Create(&ws).Error; err != nil {
			return err
		}

		member := models.WorkspaceMember{
			WorkspaceID: ws.ID,
			UserID:      ownerID,
			Role:        models.WorkspaceRoleOwner,
			JoinedAt:    time.Now().UTC(),
		}
		return tx.Create(&member).Error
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

// Delete deletes a workspace and all associated members, invitations, and projects.
func (s *WorkspaceService) Delete(workspaceID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var projectIDs []uint
		if err := tx.Model(&models.Project{}).Where("workspace_id = ?", workspaceID).Pluck("id", &projectIDs).Error; err != nil {
			return err
		}
		if len(projectIDs) > 0 {
			_ = tx.Where("project_id IN ?", projectIDs).Delete(&models.ChatMessage{}).Error
			_ = tx.Where("project_id IN ?", projectIDs).Delete(&models.Bug{}).Error
			_ = tx.Where("project_id IN ?", projectIDs).Delete(&models.Task{}).Error
			_ = tx.Where("project_id IN ?", projectIDs).Delete(&models.BoardColumn{}).Error
			_ = tx.Where("project_id IN ?", projectIDs).Delete(&models.ProjectMember{}).Error
			_ = tx.Where("workspace_id = ?", workspaceID).Delete(&models.Project{}).Error
		}
		_ = tx.Where("workspace_id = ?", workspaceID).Delete(&models.WorkspaceInvitation{}).Error
		_ = tx.Where("workspace_id = ?", workspaceID).Delete(&models.WorkspaceMember{}).Error
		res := tx.Delete(&models.Workspace{}, workspaceID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrWorkspaceNotFound
		}
		return nil
	})
}

// TransferOwnership promotes an existing member to "owner" and demotes the previous owner to "admin".
func (s *WorkspaceService) TransferOwnership(workspaceID, currentOwnerID, newOwnerID uint) error {
	if newOwnerID == 0 {
		return fmt.Errorf("%w: new_owner_id is required", ErrValidation)
	}
	if newOwnerID == currentOwnerID {
		return fmt.Errorf("%w: you are already the owner", ErrValidation)
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var target models.WorkspaceMember
		if err := tx.Where("workspace_id = ? AND user_id = ?", workspaceID, newOwnerID).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrMemberNotFound
			}
			return err
		}

		if err := tx.Model(&models.Workspace{}).Where("id = ?", workspaceID).Update("owner_id", newOwnerID).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.WorkspaceMember{}).Where("workspace_id = ? AND user_id = ?", workspaceID, newOwnerID).
			Update("role", models.WorkspaceRoleOwner).Error; err != nil {
			return err
		}
		return tx.Model(&models.WorkspaceMember{}).Where("workspace_id = ? AND user_id = ?", workspaceID, currentOwnerID).
			Update("role", models.WorkspaceRoleAdmin).Error
	})
}

// ListMembers returns all members of a workspace with their Name, Email, Role, JoinedAt, and assigned Projects.
func (s *WorkspaceService) ListMembers(workspaceID uint) ([]models.WorkspaceMemberInfo, error) {
	var members []models.WorkspaceMember
	if err := s.db.Preload("User").
		Where("workspace_id = ?", workspaceID).
		Order("CASE role WHEN 'owner' THEN 1 WHEN 'admin' THEN 2 WHEN 'member' THEN 3 ELSE 4 END ASC, joined_at ASC").
		Find(&members).Error; err != nil {
		return nil, err
	}

	var projects []models.Project
	_ = s.db.Where("workspace_id = ?", workspaceID).Order("id ASC").Find(&projects).Error
	projByID := make(map[uint]models.ProjectSummary, len(projects))
	allProjSummaries := make([]models.ProjectSummary, 0, len(projects))
	projIDs := make([]uint, 0, len(projects))
	for _, p := range projects {
		sum := models.ProjectSummary{ID: p.ID, Name: p.Name, Key: p.Key}
		projByID[p.ID] = sum
		allProjSummaries = append(allProjSummaries, sum)
		projIDs = append(projIDs, p.ID)
	}

	userProjects := make(map[uint][]models.ProjectSummary)
	if len(projIDs) > 0 {
		var pms []models.ProjectMember
		if err := s.db.Where("project_id IN ?", projIDs).Find(&pms).Error; err == nil {
			for _, pm := range pms {
				if sum, ok := projByID[pm.ProjectID]; ok {
					userProjects[pm.UserID] = append(userProjects[pm.UserID], sum)
				}
			}
		}
	}

	result := make([]models.WorkspaceMemberInfo, 0, len(members))
	for _, m := range members {
		if m.User == nil {
			continue
		}
		assigned := userProjects[m.UserID]
		if m.Role == models.WorkspaceRoleOwner || m.Role == models.WorkspaceRoleAdmin {
			assigned = allProjSummaries
		}
		if assigned == nil {
			assigned = []models.ProjectSummary{}
		}
		result = append(result, models.WorkspaceMemberInfo{
			ID:          m.ID,
			WorkspaceID: m.WorkspaceID,
			UserID:      m.UserID,
			Name:        m.User.Name,
			Email:       m.User.Email,
			Role:        m.Role,
			JoinedAt:    m.JoinedAt,
			Projects:    assigned,
		})
	}
	return result, nil
}

// AddMemberByEmail invites an existing user by email into the workspace with the specified role.
func (s *WorkspaceService) AddMemberByEmail(workspaceID uint, req models.AddWorkspaceMemberRequest) (*models.WorkspaceMemberInfo, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		return nil, fmt.Errorf("%w: email is required", ErrValidation)
	}

	role := models.WorkspaceRoleMember
	if strings.TrimSpace(req.Role) != "" {
		norm, ok := models.NormalizeWorkspaceRole(req.Role)
		if !ok || norm == models.WorkspaceRoleOwner {
			return nil, fmt.Errorf("%w: role must be admin, member, or viewer", ErrValidation)
		}
		role = norm
	}

	var user models.User
	if err := s.db.Where("LOWER(email) = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: no registered user found with email %s", ErrUserNotFound, email)
		}
		return nil, err
	}

	var existing int64
	if err := s.db.Model(&models.WorkspaceMember{}).
		Where("workspace_id = ? AND user_id = ?", workspaceID, user.ID).
		Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, ErrMemberAlreadyExist
	}

	member := models.WorkspaceMember{
		WorkspaceID: workspaceID,
		UserID:      user.ID,
		Role:        role,
		JoinedAt:    time.Now().UTC(),
	}
	if err := s.db.Create(&member).Error; err != nil {
		return nil, err
	}

	return &models.WorkspaceMemberInfo{
		ID:          member.ID,
		WorkspaceID: member.WorkspaceID,
		UserID:      user.ID,
		Name:        user.Name,
		Email:       user.Email,
		Role:        member.Role,
		JoinedAt:    member.JoinedAt,
	}, nil
}

// UpdateMemberRole changes a member's role while guaranteeing at least 1 owner remains.
func (s *WorkspaceService) UpdateMemberRole(workspaceID, targetUserID uint, rawRole string) (*models.WorkspaceMemberInfo, error) {
	role, ok := models.NormalizeWorkspaceRole(rawRole)
	if !ok {
		return nil, fmt.Errorf("%w: invalid role '%s' (allowed: owner, admin, member, viewer)", ErrValidation, rawRole)
	}

	var member models.WorkspaceMember
	if err := s.db.Preload("User").Where("workspace_id = ? AND user_id = ?", workspaceID, targetUserID).First(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMemberNotFound
		}
		return nil, err
	}

	// Prevent demoting the last owner
	if member.Role == models.WorkspaceRoleOwner && role != models.WorkspaceRoleOwner {
		var ownerCount int64
		if err := s.db.Model(&models.WorkspaceMember{}).
			Where("workspace_id = ? AND role = ?", workspaceID, models.WorkspaceRoleOwner).
			Count(&ownerCount).Error; err != nil {
			return nil, err
		}
		if ownerCount <= 1 {
			return nil, ErrLastOwner
		}
	}

	member.Role = role
	if err := s.db.Save(&member).Error; err != nil {
		return nil, err
	}

	name, email := "", ""
	if member.User != nil {
		name = member.User.Name
		email = member.User.Email
	}

	return &models.WorkspaceMemberInfo{
		ID:          member.ID,
		WorkspaceID: member.WorkspaceID,
		UserID:      member.UserID,
		Name:        name,
		Email:       email,
		Role:        member.Role,
		JoinedAt:    member.JoinedAt,
	}, nil
}

// RemoveMember removes a member from a workspace while preventing removal of the last owner.
func (s *WorkspaceService) RemoveMember(workspaceID, targetUserID uint) error {
	var member models.WorkspaceMember
	if err := s.db.Where("workspace_id = ? AND user_id = ?", workspaceID, targetUserID).First(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrMemberNotFound
		}
		return err
	}

	if member.Role == models.WorkspaceRoleOwner {
		var ownerCount int64
		if err := s.db.Model(&models.WorkspaceMember{}).
			Where("workspace_id = ? AND role = ?", workspaceID, models.WorkspaceRoleOwner).
			Count(&ownerCount).Error; err != nil {
			return err
		}
		if ownerCount <= 1 {
			return ErrLastOwner
		}
	}

	return s.db.Delete(&member).Error
}

func normalizeVisOrDefault(v string) string {
	if norm, ok := models.NormalizeWorkspaceVisibility(v); ok {
		return norm
	}
	return models.WorkspaceVisibilityPrivate
}

func (s *WorkspaceService) frontendBaseURL() string {
	if s.cfg != nil && strings.TrimSpace(s.cfg.AppFrontendURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.cfg.AppFrontendURL), "/")
	}
	return "http://localhost:5173"
}

// UpdateVisibility updates a workspace's visibility (private/public) and optionally regenerates invite_code.
func (s *WorkspaceService) UpdateVisibility(workspaceID, userID uint, req models.UpdateWorkspaceVisibilityRequest) (*models.WorkspaceWithRole, error) {
	var ws models.Workspace
	if err := s.db.First(&ws, workspaceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWorkspaceNotFound
		}
		return nil, err
	}

	if strings.TrimSpace(req.Visibility) != "" {
		vis, ok := models.NormalizeWorkspaceVisibility(req.Visibility)
		if !ok {
			return nil, fmt.Errorf("%w: visibility must be private or public", ErrValidation)
		}
		ws.Visibility = vis
	}
	if req.RegenerateCode || ws.InviteCode == "" {
		ws.InviteCode = models.GenerateRandomHexCode(12)
	}

	if err := s.db.Save(&ws).Error; err != nil {
		return nil, err
	}
	return s.GetByIDForUser(workspaceID, userID)
}

// CreateInvitation creates a 7-day email invitation with optional project_ids and triggers SMTP/log delivery.
func (s *WorkspaceService) CreateInvitation(workspaceID, inviterID uint, req models.CreateInvitationRequest) (*models.InvitationInfo, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("%w: valid email is required", ErrValidation)
	}

	role := models.WorkspaceRoleMember
	if strings.TrimSpace(req.Role) != "" {
		norm, ok := models.NormalizeWorkspaceRole(req.Role)
		if !ok || norm == models.WorkspaceRoleOwner {
			return nil, fmt.Errorf("%w: role must be admin, member, or viewer", ErrValidation)
		}
		role = norm
	}

	var ws models.Workspace
	if err := s.db.First(&ws, workspaceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWorkspaceNotFound
		}
		return nil, err
	}

	var existingUser models.User
	isRegistered := false
	if err := s.db.Where("LOWER(email) = ?", email).First(&existingUser).Error; err == nil {
		isRegistered = true
		var memberCount int64
		if err := s.db.Model(&models.WorkspaceMember{}).
			Where("workspace_id = ? AND user_id = ?", workspaceID, existingUser.ID).
			Count(&memberCount).Error; err == nil && memberCount > 0 {
			return nil, ErrMemberAlreadyExist
		}
	}

	// Validate optional project_ids belong to this workspace
	validProjectIDs := make([]uint, 0, len(req.ProjectIDs))
	assignedProjects := make([]models.ProjectSummary, 0, len(req.ProjectIDs))
	if len(req.ProjectIDs) > 0 {
		var projs []models.Project
		if err := s.db.Where("workspace_id = ? AND id IN ?", workspaceID, req.ProjectIDs).Find(&projs).Error; err != nil {
			return nil, err
		}
		for _, p := range projs {
			validProjectIDs = append(validProjectIDs, p.ID)
			assignedProjects = append(assignedProjects, models.ProjectSummary{ID: p.ID, Name: p.Name, Key: p.Key})
		}
	}

	pidJSON, _ := json.Marshal(validProjectIDs)
	token := models.GenerateRandomHexCode(32)
	inv := models.WorkspaceInvitation{
		WorkspaceID: workspaceID,
		Email:       email,
		Role:        role,
		ProjectIDs:  string(pidJSON),
		Token:       token,
		InvitedBy:   inviterID,
		Status:      models.InvitationStatusPending,
		ExpiresAt:   time.Now().UTC().Add(7 * 24 * time.Hour),
	}
	if err := s.db.Create(&inv).Error; err != nil {
		return nil, err
	}

	inviteURL := fmt.Sprintf("%s/invite?token=%s", s.frontendBaseURL(), token)
	var inviter models.User
	inviterName := "A DevFlow AI teammate"
	if err := s.db.Select("name").First(&inviter, inviterID).Error; err == nil && inviter.Name != "" {
		inviterName = inviter.Name
	}
	if s.emailSvc != nil {
		projectNames := make([]string, 0, len(assignedProjects))
		for _, p := range assignedProjects {
			projectNames = append(projectNames, fmt.Sprintf("[%s] %s", p.Key, p.Name))
		}
		_ = s.emailSvc.SendWorkspaceInvitation(email, ws.Name, role, inviterName, inviteURL, projectNames)
	}

	return &models.InvitationInfo{
		ID:            inv.ID,
		WorkspaceID:   inv.WorkspaceID,
		WorkspaceName: ws.Name,
		Email:         inv.Email,
		Role:          inv.Role,
		ProjectIDs:    validProjectIDs,
		Projects:      assignedProjects,
		Token:         inv.Token,
		InviteURL:     inviteURL,
		Status:        inv.Status,
		IsRegistered:  isRegistered,
		ExpiresAt:     inv.ExpiresAt,
		CreatedAt:     inv.CreatedAt,
	}, nil
}

// ListInvitations returns pending invitations for a workspace.
func (s *WorkspaceService) ListInvitations(workspaceID uint) ([]models.InvitationInfo, error) {
	var ws models.Workspace
	if err := s.db.First(&ws, workspaceID).Error; err != nil {
		return nil, ErrWorkspaceNotFound
	}

	var invs []models.WorkspaceInvitation
	if err := s.db.Where("workspace_id = ? AND status = ?", workspaceID, models.InvitationStatusPending).
		Order("created_at DESC").Find(&invs).Error; err != nil {
		return nil, err
	}

	out := make([]models.InvitationInfo, 0, len(invs))
	for _, inv := range invs {
		pids := parseProjectIDsJSON(inv.ProjectIDs)
		projs := s.lookupProjectSummaries(workspaceID, pids)
		out = append(out, models.InvitationInfo{
			ID:            inv.ID,
			WorkspaceID:   inv.WorkspaceID,
			WorkspaceName: ws.Name,
			Email:         inv.Email,
			Role:          inv.Role,
			ProjectIDs:    pids,
			Projects:      projs,
			Token:         inv.Token,
			InviteURL:     fmt.Sprintf("%s/invite?token=%s", s.frontendBaseURL(), inv.Token),
			Status:        inv.Status,
			ExpiresAt:     inv.ExpiresAt,
			CreatedAt:     inv.CreatedAt,
		})
	}
	return out, nil
}

// RevokeInvitation deletes/cancels a pending invitation.
func (s *WorkspaceService) RevokeInvitation(workspaceID, invID uint) error {
	res := s.db.Where("id = ? AND workspace_id = ?", invID, workspaceID).Delete(&models.WorkspaceInvitation{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrInvitationNotFound
	}
	return nil
}

// GetInvitationByToken returns public metadata about an invitation token (workspace, role, projects, is_registered).
func (s *WorkspaceService) GetInvitationByToken(token string) (*models.InvitationInfo, error) {
	cleanToken := strings.TrimSpace(token)
	if cleanToken == "" {
		return nil, ErrInvitationNotFound
	}

	var inv models.WorkspaceInvitation
	if err := s.db.Preload("Workspace").Where("token = ?", cleanToken).First(&inv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvitationNotFound
		}
		return nil, err
	}

	if inv.Status != models.InvitationStatusPending || time.Now().UTC().After(inv.ExpiresAt) {
		if inv.Status == models.InvitationStatusPending && time.Now().UTC().After(inv.ExpiresAt) {
			_ = s.db.Model(&inv).Update("status", models.InvitationStatusExpired).Error
			inv.Status = models.InvitationStatusExpired
		}
		return nil, ErrInvitationExpired
	}

	var userCount int64
	_ = s.db.Model(&models.User{}).Where("LOWER(email) = ?", strings.ToLower(inv.Email)).Count(&userCount).Error

	wsName := ""
	if inv.Workspace != nil {
		wsName = inv.Workspace.Name
	}
	pids := parseProjectIDsJSON(inv.ProjectIDs)
	projs := s.lookupProjectSummaries(inv.WorkspaceID, pids)

	return &models.InvitationInfo{
		ID:            inv.ID,
		WorkspaceID:   inv.WorkspaceID,
		WorkspaceName: wsName,
		Email:         inv.Email,
		Role:          inv.Role,
		ProjectIDs:    pids,
		Projects:      projs,
		Status:        inv.Status,
		IsRegistered:  userCount > 0,
		ExpiresAt:     inv.ExpiresAt,
		CreatedAt:     inv.CreatedAt,
	}, nil
}

// AcceptInvitation validates the token & user's email, adds workspace + project memberships, and marks accepted.
func (s *WorkspaceService) AcceptInvitation(userID uint, token string) (*models.WorkspaceWithRole, error) {
	cleanToken := strings.TrimSpace(token)
	if cleanToken == "" {
		return nil, fmt.Errorf("%w: token is required", ErrValidation)
	}

	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	var inv models.WorkspaceInvitation
	if err := s.db.Where("token = ?", cleanToken).First(&inv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvitationNotFound
		}
		return nil, err
	}

	if inv.Status != models.InvitationStatusPending || time.Now().UTC().After(inv.ExpiresAt) {
		return nil, ErrInvitationExpired
	}
	if !strings.EqualFold(strings.TrimSpace(inv.Email), strings.TrimSpace(user.Email)) {
		return nil, fmt.Errorf("%w: this invitation was sent to %s, but you are signed in as %s", ErrValidation, inv.Email, user.Email)
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existing models.WorkspaceMember
		if err := tx.Where("workspace_id = ? AND user_id = ?", inv.WorkspaceID, userID).First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Create(&models.WorkspaceMember{
				WorkspaceID: inv.WorkspaceID,
				UserID:      userID,
				Role:        inv.Role,
				JoinedAt:    time.Now().UTC(),
			}).Error; err != nil {
				return err
			}
		}

		pids := parseProjectIDsJSON(inv.ProjectIDs)
		for _, pid := range pids {
			var pmCount int64
			if err := tx.Model(&models.ProjectMember{}).Where("project_id = ? AND user_id = ?", pid, userID).Count(&pmCount).Error; err == nil && pmCount == 0 {
				_ = tx.Create(&models.ProjectMember{
					ProjectID: pid,
					UserID:    userID,
					AddedBy:   inv.InvitedBy,
				}).Error
			}
		}

		_ = tx.Model(&models.User{}).Where("id = ?", userID).Update("has_completed_onboarding", true).Error
		return tx.Model(&inv).Update("status", models.InvitationStatusAccepted).Error
	})
	if err != nil {
		return nil, err
	}

	return s.GetByIDForUser(inv.WorkspaceID, userID)
}

// JoinPublicWorkspace lets an authenticated user join a "public" workspace as "viewer" via invite_code.
func (s *WorkspaceService) JoinPublicWorkspace(userID uint, inviteCode string) (*models.WorkspaceWithRole, error) {
	code := strings.TrimSpace(inviteCode)
	if code == "" {
		return nil, ErrWorkspaceNotFound
	}

	var ws models.Workspace
	if err := s.db.Where("invite_code = ?", code).First(&ws).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWorkspaceNotFound
		}
		return nil, err
	}

	if normalizeVisOrDefault(ws.Visibility) != models.WorkspaceVisibilityPublic {
		return nil, ErrWorkspacePrivate
	}

	var existing models.WorkspaceMember
	if err := s.db.Where("workspace_id = ? AND user_id = ?", ws.ID, userID).First(&existing).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		if err := s.db.Create(&models.WorkspaceMember{
			WorkspaceID: ws.ID,
			UserID:      userID,
			Role:        models.WorkspaceRoleViewer,
			JoinedAt:    time.Now().UTC(),
		}).Error; err != nil {
			return nil, err
		}
	}

	_ = s.db.Model(&models.User{}).Where("id = ?", userID).Update("has_completed_onboarding", true).Error
	return s.GetByIDForUser(ws.ID, userID)
}

func parseProjectIDsJSON(raw string) []uint {
	if strings.TrimSpace(raw) == "" {
		return []uint{}
	}
	var ids []uint
	if err := json.Unmarshal([]byte(raw), &ids); err != nil || ids == nil {
		return []uint{}
	}
	return ids
}

func (s *WorkspaceService) lookupProjectSummaries(workspaceID uint, ids []uint) []models.ProjectSummary {
	if len(ids) == 0 {
		return []models.ProjectSummary{}
	}
	var projs []models.Project
	if err := s.db.Where("workspace_id = ? AND id IN ?", workspaceID, ids).Find(&projs).Error; err != nil {
		return []models.ProjectSummary{}
	}
	out := make([]models.ProjectSummary, 0, len(projs))
	for _, p := range projs {
		out = append(out, models.ProjectSummary{ID: p.ID, Name: p.Name, Key: p.Key})
	}
	return out
}
