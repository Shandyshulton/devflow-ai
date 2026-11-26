package database

import (
	"fmt"
	"log"
	"time"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Connect initializes the GORM database connection, runs ordered migrations + RBAC backfill
// safely, and returns the DB handle.
func Connect(cfg *config.Config) (*gorm.DB, string, error) {
	gormCfg := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	}

	var db *gorm.DB
	var activeDriver string
	var err error

	if cfg.DBDriver == "sqlite" {
		log.Printf("[database] DB_DRIVER=sqlite configured; connecting to SQLite (%s)", cfg.SQLitePath)
		db, err = connectSQLite(cfg.SQLitePath, gormCfg)
		if err != nil {
			return nil, "", fmt.Errorf("failed to connect to SQLite: %w", err)
		}
		activeDriver = "sqlite"
	} else {
		dsn := fmt.Sprintf(
			"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=UTC connect_timeout=4",
			cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort, cfg.DBSSLMode,
		)
		log.Printf("[database] Attempting PostgreSQL connection (%s:%s/%s)...", cfg.DBHost, cfg.DBPort, cfg.DBName)
		db, err = connectPostgres(dsn, gormCfg)
		if err != nil {
			log.Printf("[database] PostgreSQL unavailable (%v). Falling back automatically to SQLite (%s)...", err, cfg.SQLitePath)
			db, err = connectSQLite(cfg.SQLitePath, gormCfg)
			if err != nil {
				return nil, "", fmt.Errorf("failed to connect to fallback SQLite: %w", err)
			}
			activeDriver = "sqlite"
		} else {
			activeDriver = "postgres"
			log.Printf("[database] Connected to PostgreSQL successfully.")
		}
	}

	// Step 1: Migrate parent tables (users & workspaces)
	if err := db.AutoMigrate(&models.User{}, &models.Workspace{}, &models.WorkspaceMember{}, &models.WorkspaceInvitation{}); err != nil {
		return nil, activeDriver, fmt.Errorf("parent table auto-migration failed: %w", err)
	}

	// Step 2: Ensure initial users, default workspace, and workspace owners exist before projects/tasks/bugs FK
	defaultWorkspace, coreProject, _, _, _, err := SeedUsersWorkspacesAndProjects(db)
	if err != nil {
		return nil, activeDriver, fmt.Errorf("initial user/workspace/project bootstrap failed: %w", err)
	}

	// Step 3: Repair any legacy projects without workspace_id & ensure every workspace owner has an owner member row
	repairLegacyWorkspaceReferences(db, defaultWorkspace.ID)

	// Step 4: Migrate Project and child tables (project_members, board_columns, tasks, task_subtasks, bugs, chat_messages, comments, activity_logs, notifications)
	if err := db.AutoMigrate(&models.Project{}, &models.ProjectMember{}, &models.BoardColumn{}, &models.Task{}, &models.TaskSubtask{}, &models.Bug{}, &models.ChatMessage{}, &models.Comment{}, &models.ActivityLog{}, &models.Notification{}); err != nil {
		return nil, activeDriver, fmt.Errorf("database auto-migration failed: %w", err)
	}

	// Ensure any pre-existing tasks/bugs without valid project_id point to coreProject & backfill project_members
	repairLegacyProjectReferences(db, coreProject.ID)

	return db, activeDriver, nil
}

func repairLegacyWorkspaceReferences(db *gorm.DB, defaultWorkspaceID uint) {
	if defaultWorkspaceID == 0 {
		return
	}
	if db.Migrator().HasTable(&models.Project{}) && db.Migrator().HasColumn(&models.Project{}, "workspace_id") {
		_ = db.Exec(
			"UPDATE projects SET workspace_id = ? WHERE workspace_id IS NULL OR workspace_id = 0 OR workspace_id NOT IN (SELECT id FROM workspaces)",
			defaultWorkspaceID,
		).Error
	}

	// Mark existing users who already belong to a workspace as having completed onboarding
	if db.Migrator().HasTable(&models.User{}) && db.Migrator().HasColumn(&models.User{}, "has_completed_onboarding") {
		_ = db.Exec(
			"UPDATE users SET has_completed_onboarding = ? WHERE id IN (SELECT user_id FROM workspace_members)",
			true,
		).Error
	}

	// Backfill WorkspaceMember(role="owner") and visibility/invite_code for existing workspaces
	var workspaces []models.Workspace
	if err := db.Find(&workspaces).Error; err == nil {
		for _, ws := range workspaces {
			updates := map[string]interface{}{}
			if ws.Visibility == "" {
				updates["visibility"] = models.WorkspaceVisibilityPrivate
			}
			if ws.InviteCode == "" {
				updates["invite_code"] = models.GenerateRandomHexCode(12)
			}
			if len(updates) > 0 {
				_ = db.Model(&models.Workspace{}).Where("id = ?", ws.ID).Updates(updates).Error
			}
			if ws.OwnerID == 0 {
				continue
			}
			var count int64
			if err := db.Model(&models.WorkspaceMember{}).
				Where("workspace_id = ? AND user_id = ?", ws.ID, ws.OwnerID).
				Count(&count).Error; err == nil && count == 0 {
				_ = db.Create(&models.WorkspaceMember{
					WorkspaceID: ws.ID,
					UserID:      ws.OwnerID,
					Role:        models.WorkspaceRoleOwner,
					JoinedAt:    time.Now().UTC(),
				}).Error
			}
		}
	}
}

func repairLegacyProjectReferences(db *gorm.DB, defaultProjectID uint) {
	if defaultProjectID == 0 {
		return
	}
	if db.Migrator().HasTable(&models.Task{}) && db.Migrator().HasColumn(&models.Task{}, "project_id") {
		_ = db.Exec(
			"UPDATE tasks SET project_id = ? WHERE project_id IS NULL OR project_id NOT IN (SELECT id FROM projects)",
			defaultProjectID,
		).Error
	}
	if db.Migrator().HasTable(&models.Bug{}) && db.Migrator().HasColumn(&models.Bug{}, "project_id") {
		_ = db.Exec(
			"UPDATE bugs SET project_id = ? WHERE project_id IS NULL OR project_id NOT IN (SELECT id FROM projects)",
			defaultProjectID,
		).Error
	}

	// Light migration: ensure existing projects without any ProjectMember rows
	// automatically register their existing workspace members so legacy access remains intact.
	if db.Migrator().HasTable(&models.ProjectMember{}) {
		var projects []models.Project
		if err := db.Find(&projects).Error; err == nil {
			for _, p := range projects {
				var pmCount int64
				if err := db.Model(&models.ProjectMember{}).Where("project_id = ?", p.ID).Count(&pmCount).Error; err == nil && pmCount == 0 {
					var wsMembers []models.WorkspaceMember
					if err := db.Where("workspace_id = ?", p.WorkspaceID).Find(&wsMembers).Error; err == nil {
						for _, wm := range wsMembers {
							addedBy := p.OwnerID
							if addedBy == 0 {
								addedBy = wm.UserID
							}
							_ = db.Create(&models.ProjectMember{
								ProjectID: p.ID,
								UserID:    wm.UserID,
								AddedBy:   addedBy,
							}).Error
						}
					}
				}
			}
		}
	}
}

func connectPostgres(dsn string, gormCfg *gorm.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), gormCfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	if err := sqlDB.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func connectSQLite(path string, gormCfg *gorm.Config) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(path), gormCfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	_ = db.Exec("PRAGMA journal_mode = WAL;").Error
	_ = db.Exec("PRAGMA busy_timeout = 5000;").Error
	_ = db.Exec("PRAGMA foreign_keys = ON;").Error
	return db, nil
}
