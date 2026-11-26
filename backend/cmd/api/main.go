package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/devflow-ai/backend/docs"
	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/database"
	"github.com/devflow-ai/backend/internal/handlers"
	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/models"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"
)

// @title           DevFlow AI REST API
// @version         1.0
// @description     Intelligent Multi-Project Developer Workspace API with JWT Auth, Task/Bug Management, and Project-Aware AI Assistant.
// @BasePath        /api/v1
// @securityDefinitions.apikey  BearerAuth
// @in              header
// @name            Authorization
// @description     Type "Bearer" followed by a space and your JWT token.
func main() {
	cfg := config.Load()

	db, activeDriver, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("[fatal] Database initialization failed: %v", err)
	}

	if err := database.Seed(db); err != nil {
		log.Fatalf("[fatal] Database seeding failed: %v", err)
	}

	router := SetupRouter(cfg, db, activeDriver)

	addr := ":" + cfg.Port
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      200 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[server] DevFlow AI Backend running on http://localhost%s (db=%s, ai_provider=%s, ai_model=%s)",
			addr, activeDriver, cfg.AIProvider, cfg.AIModel)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[fatal] Server listen error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("[server] Shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[server] Forced shutdown: %v", err)
	}
	log.Println("[server] Exited cleanly.")
}

// SetupRouter wires middlewares, Swagger UI, public auth routes, and JWT-protected /api/v1 endpoints.
func SetupRouter(cfg *config.Config, db *gorm.DB, activeDriver string) *gin.Engine {
	gin.SetMode(cfg.GinMode)

	r := gin.New()
	r.Use(gin.Logger())
	r.Use(middleware.JSONRecovery())
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins))
	r.Use(middleware.RateLimitMiddleware(cfg.RateLimitRPS, cfg.RateLimitBurst))

	// Interactive Swagger OpenAPI UI
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// Initialize domain services
	authSvc := services.NewAuthService(db, cfg)
	emailSvc := services.NewEmailService(cfg)
	workspaceSvc := services.NewWorkspaceService(db, cfg, emailSvc)
	projectSvc := services.NewProjectService(db)
	templateSvc := services.NewTemplateService(db)
	dashboardSvc := services.NewDashboardService(db)
	taskSvc := services.NewTaskService(db)
	bugSvc := services.NewBugService(db)
	aiSvc := services.NewAIService(cfg, db)
	notifSvc := services.NewNotificationService(db, cfg, emailSvc)
	activitySvc := services.NewActivityService(db)
	commentSvc := services.NewCommentService(db, notifSvc)

	// Initialize HTTP handlers
	authHandler := handlers.NewAuthHandler(authSvc)
	workspaceHandler := handlers.NewWorkspaceHandler(workspaceSvc)
	projectHandler := handlers.NewProjectHandler(projectSvc)
	boardHandler := handlers.NewBoardHandler(templateSvc)
	dashboardHandler := handlers.NewDashboardHandler(dashboardSvc)
	taskHandler := handlers.NewTaskHandler(taskSvc, db, notifSvc)
	bugHandler := handlers.NewBugHandler(bugSvc, taskSvc, aiSvc, db, notifSvc)
	aiHandler := handlers.NewAIHandler(aiSvc)
	activityCommentHandler := handlers.NewActivityCommentHandler(activitySvc, commentSvc)
	notifHandler := handlers.NewNotificationHandler(notifSvc)

	v1 := r.Group("/api/v1")
	{
		// Public endpoints
		v1.GET("/health", func(c *gin.Context) {
			middleware.RespondSuccess(c, http.StatusOK, "DevFlow AI API is healthy", gin.H{
				"status":      "ok",
				"db_driver":   activeDriver,
				"ai_provider": cfg.AIProvider,
				"ai_model":    cfg.AIModel,
			})
		})

		v1.POST("/auth/register", authHandler.Register)
		v1.POST("/auth/login", authHandler.Login)
		v1.GET("/invitations/:token", workspaceHandler.GetInvitationByToken)

		// JWT-protected endpoints
		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		{
			aiRateLimiter := middleware.AIRateLimitMiddleware(15, time.Minute)
			viewerOrAbove := middleware.RequireWorkspaceRole(db, models.WorkspaceRoleOwner, models.WorkspaceRoleAdmin, models.WorkspaceRoleMember, models.WorkspaceRoleViewer)
			memberOrAbove := middleware.RequireWorkspaceRole(db, models.WorkspaceRoleOwner, models.WorkspaceRoleAdmin, models.WorkspaceRoleMember)
			adminOrAbove := middleware.RequireWorkspaceRole(db, models.WorkspaceRoleOwner, models.WorkspaceRoleAdmin)
			ownerOnly := middleware.RequireWorkspaceRole(db, models.WorkspaceRoleOwner)

			// Auth profile, onboarding skip & user directory
			protected.GET("/auth/me", authHandler.Me)
			protected.PATCH("/auth/profile", authHandler.UpdateProfile)
			protected.PATCH("/auth/password", authHandler.ChangePassword)
			protected.POST("/auth/skip-onboarding", authHandler.SkipOnboarding)
			protected.GET("/users", authHandler.ListUsers)

			// User In-App Notifications
			protected.GET("/notifications", notifHandler.List)
			protected.PATCH("/notifications/:id/read", notifHandler.MarkRead)
			protected.POST("/notifications/read-all", notifHandler.MarkAllRead)

			// Workspaces & RBAC Members / Visibility / Invitations
			protected.GET("/workspaces", workspaceHandler.List)
			protected.POST("/workspaces", workspaceHandler.Create)
			protected.POST("/workspaces/join/:invite_code", workspaceHandler.JoinPublicWorkspace)
			protected.POST("/invitations/accept", workspaceHandler.AcceptInvitation)
			protected.GET("/workspaces/:id", viewerOrAbove, workspaceHandler.GetByID)
			protected.PATCH("/workspaces/:id/visibility", adminOrAbove, workspaceHandler.UpdateVisibility)
			protected.DELETE("/workspaces/:id", ownerOnly, workspaceHandler.Delete)
			protected.POST("/workspaces/:id/transfer-ownership", ownerOnly, workspaceHandler.TransferOwnership)
			protected.GET("/workspaces/:id/members", viewerOrAbove, workspaceHandler.ListMembers)
			protected.POST("/workspaces/:id/members", adminOrAbove, workspaceHandler.AddMember)
			protected.PATCH("/workspaces/:id/members/:user_id", adminOrAbove, workspaceHandler.UpdateMemberRole)
			protected.DELETE("/workspaces/:id/members/:user_id", adminOrAbove, workspaceHandler.RemoveMember)
			protected.GET("/workspaces/:id/invitations", adminOrAbove, workspaceHandler.ListInvitations)
			protected.POST("/workspaces/:id/invitations", adminOrAbove, workspaceHandler.CreateInvitation)
			protected.DELETE("/workspaces/:id/invitations/:inv_id", adminOrAbove, workspaceHandler.RevokeInvitation)

			// Projects, Project Members & Kanban Templates / Columns
			protected.GET("/projects", viewerOrAbove, projectHandler.List)
			protected.POST("/projects", adminOrAbove, projectHandler.Create)
			protected.DELETE("/projects/:id", adminOrAbove, projectHandler.Delete)
			protected.GET("/projects/:id/members", viewerOrAbove, projectHandler.ListMembers)
			protected.POST("/projects/:id/members", adminOrAbove, projectHandler.AddMember)
			protected.DELETE("/projects/:id/members/:user_id", adminOrAbove, projectHandler.RemoveMember)
			protected.GET("/projects/:id/export/csv", viewerOrAbove, projectHandler.ExportCSV)
			protected.GET("/projects/:id/activities", viewerOrAbove, activityCommentHandler.ListActivities)
			protected.GET("/projects/:id/comments", viewerOrAbove, activityCommentHandler.ListComments)
			protected.POST("/projects/:id/comments", memberOrAbove, activityCommentHandler.CreateComment)
			protected.PATCH("/projects/:id/comments/:comment_id", memberOrAbove, activityCommentHandler.UpdateComment)
			protected.DELETE("/projects/:id/comments/:comment_id", memberOrAbove, activityCommentHandler.DeleteComment)
			protected.GET("/templates/kanban", boardHandler.ListTemplates)
			protected.POST("/projects/:id/apply-template", adminOrAbove, boardHandler.ApplyTemplate)
			protected.GET("/projects/:id/columns", viewerOrAbove, boardHandler.ListColumns)
			protected.POST("/projects/:id/columns", adminOrAbove, boardHandler.CreateColumn)
			protected.PATCH("/projects/:id/columns/:colId", adminOrAbove, boardHandler.UpdateColumn)
			protected.DELETE("/projects/:id/columns/:colId", adminOrAbove, boardHandler.DeleteColumn)

			// Dashboard Summary
			protected.GET("/dashboard/summary", viewerOrAbove, dashboardHandler.GetSummary)

			// Global Search (Command Palette)
			protected.GET("/search", viewerOrAbove, taskHandler.GlobalSearch)

			// Task Management & Subtasks
			protected.GET("/tasks", viewerOrAbove, taskHandler.List)
			protected.GET("/tasks/:id", viewerOrAbove, taskHandler.GetByID)
			protected.POST("/tasks", memberOrAbove, taskHandler.Create)
			protected.POST("/tasks/bulk", memberOrAbove, taskHandler.BulkCreate)
			protected.PATCH("/tasks/:id", memberOrAbove, taskHandler.Update)
			protected.DELETE("/tasks/:id", memberOrAbove, taskHandler.Delete)
			protected.POST("/tasks/:id/subtasks", memberOrAbove, taskHandler.CreateSubtask)
			protected.PATCH("/tasks/:id/subtasks/:subtask_id", memberOrAbove, taskHandler.UpdateSubtask)
			protected.DELETE("/tasks/:id/subtasks/:subtask_id", memberOrAbove, taskHandler.DeleteSubtask)

			// Bug Tracking
			protected.GET("/bugs", viewerOrAbove, bugHandler.List)
			protected.GET("/bugs/:id", viewerOrAbove, bugHandler.GetByID)
			protected.POST("/bugs", memberOrAbove, bugHandler.Create)
			protected.PUT("/bugs/:id", memberOrAbove, bugHandler.Update)
			protected.PATCH("/bugs/:id", memberOrAbove, bugHandler.Update)
			protected.DELETE("/bugs/:id", memberOrAbove, bugHandler.Delete)
			protected.POST("/bugs/:id/analyze", aiRateLimiter, memberOrAbove, bugHandler.Analyze)
			protected.POST("/bugs/:id/convert-to-task", memberOrAbove, bugHandler.ConvertToTask)

			// AI Assistant (rate-limited at 15 requests/minute)
			protected.POST("/ai/onboarding-setup", aiRateLimiter, aiHandler.OnboardingSetup)
			protected.POST("/ai/chat", aiRateLimiter, memberOrAbove, aiHandler.Chat)
			protected.GET("/ai/chat/history", aiRateLimiter, viewerOrAbove, aiHandler.GetChatHistory)
			protected.DELETE("/ai/chat/history", aiRateLimiter, memberOrAbove, aiHandler.ClearChatHistory)
			protected.POST("/ai/breakdown", aiRateLimiter, memberOrAbove, aiHandler.Breakdown)
		}
	}

	r.NoRoute(func(c *gin.Context) {
		middleware.RespondError(c, http.StatusNotFound, "Route not found", "The requested API endpoint does not exist")
	})

	return r
}
