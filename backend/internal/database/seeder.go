package database

import (
	"log"
	"time"

	"github.com/devflow-ai/backend/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// SeedUsersWorkspacesAndProjects ensures demo users, a default workspace with RBAC members,
// and sample projects exist before child FK constraints run.
func SeedUsersWorkspacesAndProjects(db *gorm.DB) (models.Workspace, models.Project, models.Project, models.User, models.User, error) {
	baseTime := time.Now().UTC().Add(-8 * time.Hour)

	var userCount int64
	if err := db.Model(&models.User{}).Count(&userCount).Error; err != nil {
		return models.Workspace{}, models.Project{}, models.Project{}, models.User{}, models.User{}, err
	}

	var demoUser, teammateUser models.User
	if userCount == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
		if err != nil {
			return models.Workspace{}, models.Project{}, models.Project{}, models.User{}, models.User{}, err
		}

		demoUser = models.User{
			Name:                   "Alex Rivera",
			Email:                  "demo@devflow.ai",
			PasswordHash:           string(hash),
			Role:                   models.UserRoleDeveloper,
			HasCompletedOnboarding: true,
			CreatedAt:              baseTime,
			UpdatedAt:              baseTime,
		}
		teammateUser = models.User{
			Name:                   "Sarah Chen",
			Email:                  "sarah@devflow.ai",
			PasswordHash:           string(hash),
			Role:                   models.UserRoleDeveloper,
			HasCompletedOnboarding: true,
			CreatedAt:              baseTime,
			UpdatedAt:              baseTime,
		}

		if err := db.Create(&demoUser).Error; err != nil {
			return models.Workspace{}, models.Project{}, models.Project{}, models.User{}, models.User{}, err
		}
		if err := db.Create(&teammateUser).Error; err != nil {
			return models.Workspace{}, models.Project{}, models.Project{}, models.User{}, models.User{}, err
		}
		log.Printf("[seeder] Seeded 2 demo users (demo@devflow.ai / sarah@devflow.ai).")
	} else {
		_ = db.Order("id ASC").First(&demoUser).Error
		_ = db.Where("id != ?", demoUser.ID).Order("id ASC").First(&teammateUser).Error
		if teammateUser.ID == 0 {
			teammateUser = demoUser
		}
	}

	// Ensure default Workspace exists
	var wsCount int64
	if err := db.Model(&models.Workspace{}).Count(&wsCount).Error; err != nil {
		return models.Workspace{}, models.Project{}, models.Project{}, demoUser, teammateUser, err
	}

	var defaultWs models.Workspace
	if wsCount == 0 {
		defaultWs = models.Workspace{
			Name:        "DevFlow Engineering",
			Description: "Primary multi-project engineering workspace.",
			OwnerID:     demoUser.ID,
			Visibility:  models.WorkspaceVisibilityPrivate,
			InviteCode:  models.GenerateRandomHexCode(12),
			CreatedAt:   baseTime,
			UpdatedAt:   baseTime,
		}
		if err := db.Create(&defaultWs).Error; err != nil {
			return models.Workspace{}, models.Project{}, models.Project{}, demoUser, teammateUser, err
		}

		members := []models.WorkspaceMember{
			{
				WorkspaceID: defaultWs.ID,
				UserID:      demoUser.ID,
				Role:        models.WorkspaceRoleOwner,
				JoinedAt:    baseTime,
			},
		}
		if teammateUser.ID != demoUser.ID {
			members = append(members, models.WorkspaceMember{
				WorkspaceID: defaultWs.ID,
				UserID:      teammateUser.ID,
				Role:        models.WorkspaceRoleAdmin,
				JoinedAt:    baseTime,
			})
		}
		if err := db.Create(&members).Error; err != nil {
			return models.Workspace{}, models.Project{}, models.Project{}, demoUser, teammateUser, err
		}
		log.Printf("[seeder] Seeded default workspace '%s' with RBAC members.", defaultWs.Name)
	} else {
		_ = db.Order("id ASC").First(&defaultWs).Error
	}

	if !db.Migrator().HasTable(&models.Project{}) {
		_ = db.AutoMigrate(&models.Project{})
	}

	var projectCount int64
	if err := db.Model(&models.Project{}).Count(&projectCount).Error; err != nil {
		return defaultWs, models.Project{}, models.Project{}, demoUser, teammateUser, err
	}

	var coreProject, mobileProject models.Project
	if projectCount == 0 {
		coreProject = models.Project{
			WorkspaceID: defaultWs.ID,
			Name:        "DevFlow Core Platform",
			Description: "Main AI-assisted developer workspace with task management, QA bug tracking, and sprint analytics.",
			Key:         "DFW",
			OwnerID:     demoUser.ID,
			CreatedAt:   baseTime,
			UpdatedAt:   baseTime,
		}
		mobileProject = models.Project{
			WorkspaceID: defaultWs.ID,
			Name:        "Mobile Companion App",
			Description: "Cross-platform mobile client for sprint notifications, quick bug triage, and status updates.",
			Key:         "MBL",
			OwnerID:     teammateUser.ID,
			CreatedAt:   baseTime.Add(5 * time.Minute),
			UpdatedAt:   baseTime.Add(5 * time.Minute),
		}

		if err := db.Create(&coreProject).Error; err != nil {
			return defaultWs, models.Project{}, models.Project{}, demoUser, teammateUser, err
		}
		if err := db.Create(&mobileProject).Error; err != nil {
			return defaultWs, models.Project{}, models.Project{}, demoUser, teammateUser, err
		}
		log.Printf("[seeder] Seeded 2 sample projects (DFW, MBL).")
	} else {
		_ = db.Order("id ASC").First(&coreProject).Error
		_ = db.Where("id != ?", coreProject.ID).Order("id ASC").First(&mobileProject).Error
		if mobileProject.ID == 0 {
			mobileProject = coreProject
		}
	}

	return defaultWs, coreProject, mobileProject, demoUser, teammateUser, nil
}

// Seed populates demo users, workspaces, projects, board columns, tasks, and bugs when empty.
func Seed(db *gorm.DB) error {
	baseTime := time.Now().UTC().Add(-8 * time.Hour)

	defaultWs, coreProject, mobileProject, demoUser, teammateUser, err := SeedUsersWorkspacesAndProjects(db)
	if err != nil {
		return err
	}

	repairLegacyWorkspaceReferences(db, defaultWs.ID)
	repairLegacyProjectReferences(db, coreProject.ID)

	// Seed default board columns for any seeded project that lacks columns
	for _, pid := range []uint{coreProject.ID, mobileProject.ID} {
		var colCount int64
		if err := db.Model(&models.BoardColumn{}).Where("project_id = ?", pid).Count(&colCount).Error; err == nil && colCount == 0 {
			cols := []models.BoardColumn{
				{ProjectID: pid, Name: "To Do", Slug: "to-do", Position: 0, IsDone: false},
				{ProjectID: pid, Name: "In Progress", Slug: "in-progress", Position: 1, IsDone: false},
				{ProjectID: pid, Name: "Done", Slug: "done", Position: 2, IsDone: true},
			}
			_ = db.Create(&cols).Error
		}
	}

	// Normalize legacy task status labels to column slugs
	_ = db.Model(&models.Task{}).Where("status = ?", "To Do").Update("status", "to-do").Error
	_ = db.Model(&models.Task{}).Where("status = ?", "In Progress").Update("status", "in-progress").Error
	_ = db.Model(&models.Task{}).Where("status = ?", "Done").Update("status", "done").Error

	// Seed Sample Tasks
	var taskCount int64
	if err := db.Model(&models.Task{}).Count(&taskCount).Error; err != nil {
		return err
	}

	u1 := demoUser.ID
	u2 := teammateUser.ID

	var seededTasks []models.Task
	if taskCount == 0 {
		seededTasks = []models.Task{
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u1,
				Title:       "Set up project repository",
				Description: "Initialize Git repo, create branch structure, and configure .gitignore.",
				Status:      "done",
				Priority:    models.PriorityHigh,
				CreatedAt:   baseTime.Add(10 * time.Minute),
				UpdatedAt:   baseTime.Add(10 * time.Minute),
			},
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u2,
				Title:       "Design database schema",
				Description: "Define entity relationships for users, workspaces, projects, tasks, and bugs.",
				Status:      "done",
				Priority:    models.PriorityHigh,
				CreatedAt:   baseTime.Add(20 * time.Minute),
				UpdatedAt:   baseTime.Add(20 * time.Minute),
			},
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u1,
				Title:       "Implement JWT user authentication",
				Description: "Build registration, login, and JWT middleware protection.",
				Status:      "in-progress",
				Priority:    models.PriorityHigh,
				CreatedAt:   baseTime.Add(30 * time.Minute),
				UpdatedAt:   baseTime.Add(30 * time.Minute),
			},
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u2,
				Title:       "Build multi-project REST API endpoints",
				Description: "Create CRUD endpoints scoped by project_id following REST conventions.",
				Status:      "in-progress",
				Priority:    models.PriorityMedium,
				CreatedAt:   baseTime.Add(40 * time.Minute),
				UpdatedAt:   baseTime.Add(40 * time.Minute),
			},
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u1,
				Title:       "Develop dashboard UI & progress bar",
				Description: "Implement main dashboard with stat cards, assignee badges, and progress indicators.",
				Status:      "to-do",
				Priority:    models.PriorityMedium,
				CreatedAt:   baseTime.Add(50 * time.Minute),
				UpdatedAt:   baseTime.Add(50 * time.Minute),
			},
			{
				ProjectID:   coreProject.ID,
				AssigneeID:  &u2,
				Title:       "Integrate CI/CD pipeline",
				Description: "Configure GitHub Actions for automated Go and TypeScript builds.",
				Status:      "to-do",
				Priority:    models.PriorityLow,
				CreatedAt:   baseTime.Add(60 * time.Minute),
				UpdatedAt:   baseTime.Add(60 * time.Minute),
			},
			{
				ProjectID:   mobileProject.ID,
				AssigneeID:  &u2,
				Title:       "Scaffold React Native navigation shell",
				Description: "Configure bottom tab navigator and auth stack screens.",
				Status:      "done",
				Priority:    models.PriorityHigh,
				CreatedAt:   baseTime.Add(70 * time.Minute),
				UpdatedAt:   baseTime.Add(80 * time.Minute),
			},
			{
				ProjectID:   mobileProject.ID,
				AssigneeID:  &u1,
				Title:       "Implement push notification service",
				Description: "Deliver real-time alerts when Critical bugs are assigned to a developer.",
				Status:      "in-progress",
				Priority:    models.PriorityHigh,
				CreatedAt:   baseTime.Add(80 * time.Minute),
				UpdatedAt:   baseTime.Add(80 * time.Minute),
			},
			{
				ProjectID:   mobileProject.ID,
				AssigneeID:  &u2,
				Title:       "Add offline task queue sync",
				Description: "Cache status updates offline and replay mutations upon reconnection.",
				Status:      "to-do",
				Priority:    models.PriorityMedium,
				CreatedAt:   baseTime.Add(90 * time.Minute),
				UpdatedAt:   baseTime.Add(90 * time.Minute),
			},
		}

		if err := db.Create(&seededTasks).Error; err != nil {
			return err
		}
		log.Printf("[seeder] Seeded %d sample tasks across 2 projects.", len(seededTasks))
	}

	var bugCount int64
	if err := db.Model(&models.Bug{}).Count(&bugCount).Error; err != nil {
		return err
	}

	if bugCount == 0 {
		var authTaskID, apiTaskID, dashTaskID, pushTaskID *uint
		if len(seededTasks) >= 8 {
			tAuth := seededTasks[2].ID
			tAPI := seededTasks[3].ID
			tDash := seededTasks[4].ID
			tPush := seededTasks[7].ID
			authTaskID = &tAuth
			apiTaskID = &tAPI
			dashTaskID = &tDash
			pushTaskID = &tPush
		}

		seedBugs := []models.Bug{
			{
				ProjectID:        coreProject.ID,
				TaskID:           authTaskID,
				AssigneeID:       &u1,
				BugCode:          "BUG-001",
				Title:            "Login form does not clear password on invalid credentials",
				Description:      "After a failed login attempt the password field is retained, causing confusion for users.",
				RelatedFeature:   "User Authentication",
				StepsToReproduce: "1. Go to Login page\n2. Enter wrong password\n3. Click Sign In",
				ExpectedResult:   "Password field clears and error banner focuses.",
				ActualResult:     "Password field retains its value after failure.",
				Severity:         models.BugSeverityHigh,
				Priority:         models.PriorityHigh,
				Status:           models.BugStatusOpen,
				CreatedAt:        baseTime.Add(15 * time.Minute),
				UpdatedAt:        baseTime.Add(15 * time.Minute),
			},
			{
				ProjectID:        coreProject.ID,
				TaskID:           dashTaskID,
				AssigneeID:       &u2,
				BugCode:          "BUG-002",
				Title:            "Dashboard stats flash 0 before initial fetch completes",
				Description:      "Stat counters briefly display 0 if loading skeleton is bypassed during project switch.",
				RelatedFeature:   "Dashboard",
				StepsToReproduce: "Switch between projects rapidly from the sidebar.",
				ExpectedResult:   "Smooth transition or loading indicator.",
				ActualResult:     "Stats flash stale values briefly.",
				Severity:         models.BugSeverityMedium,
				Priority:         models.PriorityMedium,
				Status:           models.BugStatusInProgress,
				CreatedAt:        baseTime.Add(25 * time.Minute),
				UpdatedAt:        baseTime.Add(25 * time.Minute),
			},
			{
				ProjectID:        coreProject.ID,
				TaskID:           apiTaskID,
				AssigneeID:       &u2,
				BugCode:          "BUG-003",
				Title:            "Empty task title returns unhandled error when validation skipped",
				Description:      "Whitespace-only task titles must be rejected with HTTP 400 validation error.",
				RelatedFeature:   "Task Management",
				StepsToReproduce: "Send POST /api/v1/tasks with title containing spaces only.",
				ExpectedResult:   "400 Bad Request with clear validation message.",
				ActualResult:     "Request reaches persistence layer if not trimmed.",
				Severity:         models.BugSeverityHigh,
				Priority:         models.PriorityHigh,
				Status:           models.BugStatusResolved,
				CreatedAt:        baseTime.Add(35 * time.Minute),
				UpdatedAt:        baseTime.Add(35 * time.Minute),
			},
			{
				ProjectID:        coreProject.ID,
				TaskID:           dashTaskID,
				AssigneeID:       &u1,
				BugCode:          "BUG-004",
				Title:            "Filter dropdown overlaps task cards on 360px viewport",
				Description:      "On narrow mobile viewports, filter controls wrap unevenly.",
				RelatedFeature:   "Task Management",
				StepsToReproduce: "Resize browser viewport to 360px width and open Tasks view.",
				ExpectedResult:   "Filter controls stack cleanly.",
				ActualResult:     "Select elements clip slightly on right edge.",
				Severity:         models.BugSeverityLow,
				Priority:         models.PriorityLow,
				Status:           models.BugStatusOpen,
				CreatedAt:        baseTime.Add(45 * time.Minute),
				UpdatedAt:        baseTime.Add(45 * time.Minute),
			},
			{
				ProjectID:        mobileProject.ID,
				TaskID:           pushTaskID,
				AssigneeID:       &u1,
				BugCode:          "BUG-005",
				Title:            "Duplicate push notification token registered on app resume",
				Description:      "Foregrounding the mobile app registers a duplicate FCM token.",
				RelatedFeature:   "Push Notifications",
				StepsToReproduce: "Background the mobile app and reopen it twice.",
				ExpectedResult:   "Device token upserts idempotently.",
				ActualResult:     "Duplicate token row causes double notifications.",
				Severity:         models.BugSeverityCritical,
				Priority:         models.PriorityHigh,
				Status:           models.BugStatusOpen,
				CreatedAt:        baseTime.Add(55 * time.Minute),
				UpdatedAt:        baseTime.Add(55 * time.Minute),
			},
		}

		if err := db.Create(&seedBugs).Error; err != nil {
			return err
		}
		log.Printf("[seeder] Seeded %d sample bugs across 2 projects.", len(seedBugs))
	}

	return nil
}
