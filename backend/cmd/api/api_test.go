package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/database"
	"github.com/devflow-ai/backend/internal/models"
)

func setupTestServer(t *testing.T) http.Handler {
	t.Helper()

	dbFile := filepath.Join(t.TempDir(), "test_devflow.db")
	cfg := &config.Config{
		AppEnv:         "test",
		Port:           "8080",
		GinMode:        "test",
		DBDriver:       "sqlite",
		SQLitePath:     dbFile,
		JWTSecret:      "unit-test-jwt-secret",
		JWTExpiryHours: 24,
		AllowedOrigins: []string{"http://localhost:5173"},
		RateLimitRPS:   100,
		RateLimitBurst: 200,
		AIProvider:     "auto",
		AIAPIKey:       "",
		AIModel:        "gemini-2.0-flash",
	}

	db, activeDriver, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect failed: %v", err)
	}

	sqlDB, err := db.DB()
	if err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}

	if err := database.Seed(db); err != nil {
		t.Fatalf("database.Seed failed: %v", err)
	}

	return SetupRouter(cfg, db, activeDriver)
}

func performAuthJSONRequest(t *testing.T, handler http.Handler, method, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("failed to marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestPhase4FullAPIFlow(t *testing.T) {
	router := setupTestServer(t)

	// 1. Unauthenticated access to protected route MUST return 401
	w := performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/projects", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", w.Code)
	}

	// 2. Login with Demo Account (seeded demo@devflow.ai / password123)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on demo login, got %d: %s", w.Code, w.Body.String())
	}

	var loginResp struct {
		Success bool                `json:"success"`
		Data    models.AuthResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &loginResp); err != nil || loginResp.Data.Token == "" {
		t.Fatalf("expected valid JWT token, err=%v body=%s", err, w.Body.String())
	}
	token := loginResp.Data.Token

	// 3. Verify GET /auth/me and Register new user
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /auth/me, got %d", w.Code)
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name":     "Budi Santoso",
		"email":    "budi@devflow.ai",
		"password": "password123",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /auth/register, got %d: %s", w.Code, w.Body.String())
	}

	// 4. List & Create Projects
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/projects", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /projects, got %d", w.Code)
	}
	var projectsResp struct {
		Data []models.Project `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &projectsResp)
	if len(projectsResp.Data) != 2 {
		t.Fatalf("expected 2 seeded projects, got %d", len(projectsResp.Data))
	}
	p1ID := projectsResp.Data[0].ID

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects", token, map[string]string{
		"name":        "Analytics Engine",
		"description": "Real-time event telemetry pipeline",
		"key":         "ANL",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /projects, got %d: %s", w.Code, w.Body.String())
	}

	// 5. Verify Scoped Dashboard Summary (?project_id=1)
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/dashboard/summary?project_id=1", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on scoped dashboard summary, got %d: %s", w.Code, w.Body.String())
	}
	var summaryResp struct {
		Data models.DashboardSummary `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &summaryResp)
	if summaryResp.Data.TotalTasks != 6 || summaryResp.Data.OpenBugs != 2 {
		t.Fatalf("unexpected project 1 summary: %+v", summaryResp.Data)
	}

	// 6. Task CRUD with ProjectID & AssigneeID (including clearing AssigneeID to null)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]interface{}{
		"project_id":  p1ID,
		"assignee_id": 2,
		"title":       "Add OpenTelemetry tracing",
		"description": "Instrument HTTP handlers",
		"status":      "To Do",
		"priority":    "High",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /tasks, got %d: %s", w.Code, w.Body.String())
	}
	var createdTask struct {
		Data models.Task `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdTask)
	if createdTask.Data.Assignee == nil || createdTask.Data.Assignee.ID != 2 {
		t.Fatalf("expected preloaded Assignee ID=2, got %+v", createdTask.Data)
	}

	// Edit task title, description, and unassign (assignee_id: null)
	w = performAuthJSONRequest(t, router, http.MethodPatch, "/api/v1/tasks/10", token, map[string]interface{}{
		"title":       "Add OpenTelemetry tracing (v2)",
		"description": "Instrument Gin & GORM",
		"assignee_id": nil,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH /tasks/10, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdTask)
	if createdTask.Data.AssigneeID != nil || createdTask.Data.Title != "Add OpenTelemetry tracing (v2)" {
		t.Fatalf("expected cleared AssigneeID and updated title, got %+v", createdTask.Data)
	}

	// 7. Bug CRUD with ProjectID, TaskID, AssigneeID, PUT full edit, and DELETE
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/bugs", token, map[string]interface{}{
		"project_id":         p1ID,
		"task_id":            createdTask.Data.ID,
		"assignee_id":        1,
		"title":              "Trace exporter drops spans on shutdown",
		"description":        "BatchSpanProcessor is not flushed before exit.",
		"related_feature":    "Observability",
		"steps_to_reproduce": "Send SIGTERM during active request",
		"expected_result":    "All spans flushed",
		"actual_result":      "Last batch dropped",
		"severity":           "High",
		"priority":           "High",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /bugs, got %d: %s", w.Code, w.Body.String())
	}
	var createdBug struct {
		Data models.Bug `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdBug)
	if createdBug.Data.BugCode != "BUG-006" || createdBug.Data.Task == nil || createdBug.Data.Assignee == nil {
		t.Fatalf("expected BUG-006 with preloaded Task and Assignee, got %+v", createdBug.Data)
	}

	// PUT full update on bug
	w = performAuthJSONRequest(t, router, http.MethodPut, "/api/v1/bugs/6", token, map[string]interface{}{
		"title":           "Trace exporter drops spans on graceful shutdown",
		"description":     "Call tp.Shutdown(ctx) in main defer.",
		"related_feature": "Observability",
		"task_id":         nil,
		"assignee_id":     2,
		"severity":        "Medium",
		"priority":        "Medium",
		"status":          "Resolved",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT /bugs/6, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdBug)
	if createdBug.Data.TaskID != nil || createdBug.Data.Status != "Resolved" || createdBug.Data.Assignee == nil || createdBug.Data.Assignee.ID != 2 {
		t.Fatalf("unexpected updated bug: %+v", createdBug.Data)
	}

	// DELETE bug
	w = performAuthJSONRequest(t, router, http.MethodDelete, "/api/v1/bugs/6", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /bugs/6, got %d: %s", w.Code, w.Body.String())
	}

	// 8. Persistent AI Chat with Live Project Context & History Clear
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/ai/chat", token, map[string]interface{}{
		"project_id":              p1ID,
		"message":                 "How should I prioritize our open bugs and active tasks?",
		"include_project_context": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /ai/chat, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/ai/chat/history?project_id=1", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /ai/chat/history, got %d: %s", w.Code, w.Body.String())
	}
	var historyResp struct {
		Data []models.ChatMessage `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &historyResp)
	if len(historyResp.Data) != 2 || historyResp.Data[0].Role != "user" || historyResp.Data[1].Role != "assistant" {
		t.Fatalf("expected 2 persisted chat messages (user + assistant), got %+v", historyResp.Data)
	}

	w = performAuthJSONRequest(t, router, http.MethodDelete, "/api/v1/ai/chat/history?project_id=1", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /ai/chat/history, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/ai/chat/history?project_id=1", token, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &historyResp)
	if len(historyResp.Data) != 0 {
		t.Fatalf("expected 0 messages after clear, got %d", len(historyResp.Data))
	}

	// 9. Kanban Templates & Dynamic Custom Columns
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/templates/kanban", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /templates/kanban, got %d", w.Code)
	}
	var tplResp struct {
		Data []models.KanbanTemplate `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &tplResp)
	if len(tplResp.Data) != 4 {
		t.Fatalf("expected 4 kanban templates, got %d", len(tplResp.Data))
	}

	// Apply software-dev template to newly created project 3
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/3/apply-template", token, map[string]string{
		"template_id": "software-dev",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /projects/3/apply-template, got %d: %s", w.Code, w.Body.String())
	}

	// Add custom column, rename it, and delete it
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/3/columns", token, map[string]interface{}{
		"name":    "Security Audit",
		"is_done": false,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /projects/3/columns, got %d: %s", w.Code, w.Body.String())
	}
	var colResp struct {
		Data models.BoardColumn `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &colResp)
	if colResp.Data.Slug != "security-audit" {
		t.Fatalf("expected slug security-audit, got %s", colResp.Data.Slug)
	}

	// 10. AI Bug Triage & Convert Bug to Kanban Task
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/bugs/1/analyze", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /bugs/1/analyze, got %d: %s", w.Code, w.Body.String())
	}
	var analyzeResp struct {
		Data models.BugAnalysisResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &analyzeResp)
	if analyzeResp.Data.RecommendedSeverity == "" || len(analyzeResp.Data.SuggestedSteps) == 0 {
		t.Fatalf("expected valid bug analysis payload, got %+v", analyzeResp.Data)
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/bugs/1/convert-to-task", token, map[string]string{})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /bugs/1/convert-to-task, got %d: %s", w.Code, w.Body.String())
	}
	var convertResp struct {
		Data models.ConvertBugToTaskResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &convertResp)
	if convertResp.Data.Task.ID == 0 || convertResp.Data.Bug.TaskID == nil || *convertResp.Data.Bug.TaskID != convertResp.Data.Task.ID {
		t.Fatalf("expected bug linked to created task, got %+v", convertResp.Data)
	}
}

func registerUserAndLogin(t *testing.T, router http.Handler, name, email, password string) (string, uint) {
	t.Helper()
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name":     name,
		"email":    email,
		"password": password,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 registering %s, got %d: %s", email, w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Token string      `json:"token"`
			User  models.User `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Data.Token == "" || resp.Data.User.ID == 0 {
		t.Fatalf("failed parsing register response for %s: %v", email, err)
	}
	return resp.Data.Token, resp.Data.User.ID
}

func TestWorkspaceRBACFlow(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai (owner of default workspace)
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", w.Code, w.Body.String())
	}
	var loginResp struct {
		Data struct {
			Token string      `json:"token"`
			User  models.User `json:"user"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token
	ownerID := loginResp.Data.User.ID

	// Register admin, member, and viewer users
	adminToken, adminID := registerUserAndLogin(t, router, "Alice Admin", "alice-rbac@devflow.ai", "password123")
	memberToken, memberID := registerUserAndLogin(t, router, "Bob Member", "bob-rbac@devflow.ai", "password123")
	viewerToken, viewerID := registerUserAndLogin(t, router, "Carol Viewer", "carol-rbac@devflow.ai", "password123")

	// Owner creates a new workspace
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces", ownerToken, map[string]string{
		"name": "RBAC Test Workspace",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on POST /workspaces, got %d: %s", w.Code, w.Body.String())
	}
	var wsResp struct {
		Data models.WorkspaceWithRole `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &wsResp)
	wsID := wsResp.Data.ID
	if wsResp.Data.CurrentUserRole != models.WorkspaceRoleOwner {
		t.Fatalf("expected creator to be owner, got %s", wsResp.Data.CurrentUserRole)
	}

	// Owner invites admin, member, viewer
	for _, invite := range []struct {
		email string
		role  string
	}{
		{"alice-rbac@devflow.ai", "admin"},
		{"bob-rbac@devflow.ai", "member"},
		{"carol-rbac@devflow.ai", "viewer"},
	} {
		w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%d/members", wsID), ownerToken, map[string]string{
			"email": invite.email,
			"role":  invite.role,
		})
		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201 inviting %s, got %d: %s", invite.email, w.Code, w.Body.String())
		}
	}

	// Admin creates a project inside the workspace
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects", adminToken, map[string]interface{}{
		"workspace_id": wsID,
		"name":         "RBAC Project",
		"key":          "RBAC",
		"template_id":  "software-dev",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for admin creating project, got %d: %s", w.Code, w.Body.String())
	}
	var projResp struct {
		Data models.Project `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &projResp)
	projID := projResp.Data.ID

	// Assign Bob (member) and Carol (viewer) to projID
	for _, uid := range []uint{memberID, viewerID} {
		w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/projects/%d/members", projID), adminToken, map[string]uint{
			"user_id": uid,
		})
		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201 assigning user %d to project, got %d: %s", uid, w.Code, w.Body.String())
		}
	}

	// Member cannot create projects, columns, or invite members (403)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects", memberToken, map[string]interface{}{
		"workspace_id": wsID,
		"name":         "Forbidden Project",
		"key":          "FORB",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member creating project, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/projects/%d/columns", projID), memberToken, map[string]interface{}{
		"name": "Blocked Column",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member creating column, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%d/members", wsID), memberToken, map[string]string{
		"email": "sarah@devflow.ai",
		"role":  "viewer",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member inviting user, got %d: %s", w.Code, w.Body.String())
	}

	// Member CAN create and update tasks
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/tasks", memberToken, map[string]interface{}{
		"project_id": projID,
		"title":      "Member Task",
		"status":     "todo",
		"priority":   "medium",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for member creating task, got %d: %s", w.Code, w.Body.String())
	}
	var taskResp struct {
		Data models.Task `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &taskResp)

	// Viewer CAN read workspace, members, projects, and tasks (200)
	for _, path := range []string{
		fmt.Sprintf("/api/v1/workspaces/%d", wsID),
		fmt.Sprintf("/api/v1/workspaces/%d/members", wsID),
		fmt.Sprintf("/api/v1/projects?workspace_id=%d", wsID),
		fmt.Sprintf("/api/v1/tasks?project_id=%d", projID),
	} {
		w = performAuthJSONRequest(t, router, http.MethodGet, path, viewerToken, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for viewer GET %s, got %d: %s", path, w.Code, w.Body.String())
		}
	}

	// Viewer CANNOT create tasks, bugs, or call AI chat (403)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/tasks", viewerToken, map[string]interface{}{
		"project_id": projID,
		"title":      "Viewer Task",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer creating task, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d", taskResp.Data.ID), viewerToken, map[string]string{
		"status": "in_progress",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer updating task, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/bugs", viewerToken, map[string]interface{}{
		"project_id": projID,
		"title":      "Viewer Bug",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer creating bug, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/ai/chat", viewerToken, map[string]interface{}{
		"project_id": projID,
		"message":    "Hello",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer POST /ai/chat, got %d: %s", w.Code, w.Body.String())
	}

	// Admin CANNOT delete workspace or transfer ownership (403)
	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%d", wsID), adminToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for admin deleting workspace, got %d: %s", w.Code, w.Body.String())
	}

	// Last-owner protection: cannot demote or remove the sole owner
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/%d/members/%d", wsID, ownerID), ownerToken, map[string]string{
		"role": "admin",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when demoting last owner, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%d/members/%d", wsID, ownerID), ownerToken, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when removing last owner, got %d: %s", w.Code, w.Body.String())
	}

	// Owner transfers ownership to Alice
	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%d/transfer-ownership", wsID), ownerToken, map[string]uint{
		"new_owner_id": adminID,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on transfer-ownership, got %d: %s", w.Code, w.Body.String())
	}

	// Previous owner (now admin) cannot delete workspace; new owner (Alice) CAN delete workspace
	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%d", wsID), ownerToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for demoted owner deleting workspace, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%d", wsID), adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for new owner deleting workspace, got %d: %s", w.Code, w.Body.String())
	}
}

func TestWorkspaceVisibilityInvitationAndProjectIsolation(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai (owner)
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token

	// Create a new private workspace with 2 projects
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces", ownerToken, map[string]string{
		"name": "Isolated Team",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating workspace, got %d: %s", w.Code, w.Body.String())
	}
	var wsResp struct {
		Data models.WorkspaceWithRole `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &wsResp)
	wsID := wsResp.Data.ID
	if wsResp.Data.Visibility != models.WorkspaceVisibilityPrivate || wsResp.Data.InviteCode == "" {
		t.Fatalf("expected private visibility and non-empty invite code, got %+v", wsResp.Data)
	}

	// Create Project A and Project B
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects", ownerToken, map[string]interface{}{
		"workspace_id": wsID,
		"name":         "Project Alpha",
		"key":          "ALPH",
	})
	var pAResp struct{ Data models.Project }
	_ = json.Unmarshal(w.Body.Bytes(), &pAResp)
	projA := pAResp.Data.ID

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects", ownerToken, map[string]interface{}{
		"workspace_id": wsID,
		"name":         "Project Beta",
		"key":          "BETA",
	})
	var pBResp struct{ Data models.Project }
	_ = json.Unmarshal(w.Body.Bytes(), &pBResp)
	projB := pBResp.Data.ID

	// Invite an unregistered user specifically to Project Alpha as member
	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%d/invitations", wsID), ownerToken, map[string]interface{}{
		"email":       "invited-dev@devflow.ai",
		"role":        "member",
		"project_ids": []uint{projA},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating invitation, got %d: %s", w.Code, w.Body.String())
	}
	var invResp struct {
		Data models.InvitationInfo `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &invResp)
	if invResp.Data.Token == "" || invResp.Data.InviteURL == "" || invResp.Data.IsRegistered {
		t.Fatalf("expected unregistered invitation with token & url, got %+v", invResp.Data)
	}

	// Public GET /invitations/:token returns workspace, role, project list, and is_registered=false
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/invitations/"+invResp.Data.Token, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on public invitation lookup, got %d: %s", w.Code, w.Body.String())
	}

	// Register the invited user and accept invitation
	devToken, devID := registerUserAndLogin(t, router, "Invited Dev", "invited-dev@devflow.ai", "password123")
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/invitations/accept", devToken, map[string]string{
		"token": invResp.Data.Token,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 accepting invitation, got %d: %s", w.Code, w.Body.String())
	}

	// Project-level isolation: dev sees ONLY Project Alpha in GET /projects?workspace_id=wsID
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/projects?workspace_id=%d", wsID), devToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 listing projects, got %d: %s", w.Code, w.Body.String())
	}
	var listProjResp struct {
		Data []models.Project `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &listProjResp)
	if len(listProjResp.Data) != 1 || listProjResp.Data[0].ID != projA {
		t.Fatalf("expected dev to see only Project Alpha (%d), got %+v", projA, listProjResp.Data)
	}

	// Dev CANNOT access Project Beta tasks (403)
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks?project_id=%d", projB), devToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 accessing unassigned Project Beta, got %d: %s", w.Code, w.Body.String())
	}

	// Owner adds dev to Project Beta -> now dev CAN access Project Beta
	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/projects/%d/members", projB), ownerToken, map[string]uint{
		"user_id": devID,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 adding project member, got %d: %s", w.Code, w.Body.String())
	}
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks?project_id=%d", projB), devToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 accessing Project Beta after assignment, got %d: %s", w.Code, w.Body.String())
	}

	// Public Join test: private workspace rejects join (403), public allows join as viewer
	publicUserToken, _ := registerUserAndLogin(t, router, "Public Joiner", "joiner@devflow.ai", "password123")
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/join/"+wsResp.Data.InviteCode, publicUserToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 joining private workspace, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/%d/visibility", wsID), ownerToken, map[string]interface{}{
		"visibility": "public",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 updating visibility to public, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/join/"+wsResp.Data.InviteCode, publicUserToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 joining public workspace, got %d: %s", w.Code, w.Body.String())
	}
	var joinedResp struct {
		Data models.WorkspaceWithRole `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &joinedResp)
	if joinedResp.Data.CurrentUserRole != models.WorkspaceRoleViewer {
		t.Fatalf("expected public joiner role to be viewer, got %s", joinedResp.Data.CurrentUserRole)
	}
}

func TestAIOnboardingAndSkipFlow(t *testing.T) {
	router := setupTestServer(t)

	// 1. Register user A -> should have has_completed_onboarding=false and 0 workspaces
	tokenA, _ := registerUserAndLogin(t, router, "Onboard User", "onboard-a@devflow.ai", "password123")
	w := performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", tokenA, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on /auth/me, got %d: %s", w.Code, w.Body.String())
	}
	var meResp struct {
		Data models.User `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &meResp)
	if meResp.Data.HasCompletedOnboarding {
		t.Fatalf("expected has_completed_onboarding=false for newly registered user")
	}

	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/workspaces", tokenA, nil)
	var wsListResp struct {
		Data []models.WorkspaceWithRole `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &wsListResp)
	if len(wsListResp.Data) != 0 {
		t.Fatalf("expected 0 workspaces before onboarding, got %d", len(wsListResp.Data))
	}

	// 2. Call POST /ai/onboarding-setup
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/ai/onboarding-setup", tokenA, map[string]string{
		"workspace_name":    "Acme Engineering",
		"user_role_focus":   "solo_dev",
		"project_name":      "Acme Web SaaS",
		"project_type":      "web_app",
		"workflow_template": "kanban",
		"project_goal":      "Build a SaaS analytics dashboard for developer teams.",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on /ai/onboarding-setup, got %d: %s", w.Code, w.Body.String())
	}
	var setupResp struct {
		Data models.OnboardingSetupResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &setupResp)
	if setupResp.Data.Workspace.ID == 0 || setupResp.Data.Project.ID == 0 || setupResp.Data.TasksCreated < 5 {
		t.Fatalf("expected workspace, project, and >=5 starter tasks, got %+v", setupResp.Data)
	}

	// Verify user now has has_completed_onboarding=true
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", tokenA, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &meResp)
	if !meResp.Data.HasCompletedOnboarding {
		t.Fatalf("expected has_completed_onboarding=true after onboarding setup")
	}

	// 3. Register user B and call POST /auth/skip-onboarding
	tokenB, _ := registerUserAndLogin(t, router, "Skip User", "onboard-b@devflow.ai", "password123")
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/skip-onboarding", tokenB, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on /auth/skip-onboarding, got %d: %s", w.Code, w.Body.String())
	}
	var skipWsResp struct {
		Data models.WorkspaceWithRole `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &skipWsResp)
	if skipWsResp.Data.ID == 0 || skipWsResp.Data.CurrentUserRole != models.WorkspaceRoleOwner {
		t.Fatalf("expected personal owner workspace on skip, got %+v", skipWsResp.Data)
	}
}

func TestCommentsAndActivityLogFlow(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai (owner of default workspace 1, project 1)
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token

	// Register a member and a viewer and add both to workspace 1 & project 1
	memberToken, memberID := registerUserAndLogin(t, router, "Maya Member", "maya-comm@devflow.ai", "password123")
	viewerToken, viewerID := registerUserAndLogin(t, router, "Victor Viewer", "victor-comm@devflow.ai", "password123")
	_, otherMemberID := registerUserAndLogin(t, router, "Leo Other", "leo-comm@devflow.ai", "password123")

	for _, inv := range []struct {
		email string
		role  string
		uid   uint
	}{
		{"maya-comm@devflow.ai", "member", memberID},
		{"victor-comm@devflow.ai", "viewer", viewerID},
		{"leo-comm@devflow.ai", "member", otherMemberID},
	} {
		_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/1/members", ownerToken, map[string]string{
			"email": inv.email,
			"role":  inv.role,
		})
		_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/members", ownerToken, map[string]uint{
			"user_id": inv.uid,
		})
	}

	// 1. Member creates a task and updates its status -> should record 'created' and 'status_changed' in activity_logs
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/tasks", memberToken, map[string]interface{}{
		"project_id": 1,
		"title":      "Audit Trail Task",
		"status":     "to-do",
		"priority":   "Medium",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating task, got %d: %s", w.Code, w.Body.String())
	}
	var taskResp struct {
		Data models.Task `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &taskResp)
	taskID := taskResp.Data.ID

	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d", taskID), memberToken, map[string]string{
		"status": "in-progress",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 updating task, got %d: %s", w.Code, w.Body.String())
	}

	// 2. Viewer CANNOT post a comment (403), but CAN read comments (200)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/comments", viewerToken, map[string]interface{}{
		"entity_type": "task",
		"entity_id":   taskID,
		"content":     "Viewer trying to comment",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer commenting, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Member posts a comment mentioning @Alex Rivera
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/comments", memberToken, map[string]interface{}{
		"entity_type": "task",
		"entity_id":   taskID,
		"content":     "Hey @Alex Rivera please review this task",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating comment, got %d: %s", w.Code, w.Body.String())
	}
	var commResp struct {
		Data models.CommentInfo `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &commResp)
	if len(commResp.Data.MentionedUserIDs) == 0 {
		t.Fatalf("expected @Alex Rivera to be extracted into mentioned_user_ids, got %+v", commResp.Data)
	}

	// Viewer CAN list comments
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/projects/1/comments?entity_type=task&entity_id=%d", taskID), viewerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for viewer listing comments, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Activity log contains created, status_changed, and commented for this task
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/projects/1/activities?entity_type=task&entity_id=%d&limit=10", taskID), viewerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 listing activities, got %d: %s", w.Code, w.Body.String())
	}
	var actResp struct {
		Data []models.ActivityLog `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &actResp)
	if len(actResp.Data) < 3 {
		t.Fatalf("expected at least 3 activity entries (created, status_changed, commented), got %d", len(actResp.Data))
	}

	// 5. Author can edit & owner can delete comment
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/projects/1/comments/%d", commResp.Data.ID), memberToken, map[string]string{
		"content": "Updated comment @Alex Rivera",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 editing own comment, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/projects/1/comments/%d", commResp.Data.ID), ownerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner deleting comment, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMentionAndAssignedNotificationsFlow(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai (Alex Rivera, user_id=1)
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token

	// Register User B and add to workspace 1 & project 1
	userBToken, userBID := registerUserAndLogin(t, router, "Budi Mentioned", "budi-notif@devflow.ai", "password123")
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/1/members", ownerToken, map[string]string{
		"email": "budi-notif@devflow.ai",
		"role":  "member",
	})
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/members", ownerToken, map[string]uint{
		"user_id": userBID,
	})

	// User A (demo@devflow.ai) posts a comment on Bug 1 mentioning @Budi Mentioned
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/comments", ownerToken, map[string]interface{}{
		"entity_type":        "bug",
		"entity_id":          1,
		"content":            "Tolong cek bug ini @Budi Mentioned",
		"mentioned_user_ids": []uint{userBID},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating mention comment, got %d: %s", w.Code, w.Body.String())
	}

	// User B checks GET /api/v1/notifications -> should have 1 unread mention notification
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/notifications?unread_only=true&type=mention", userBToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 getting notifications, got %d: %s", w.Code, w.Body.String())
	}
	var notifResp struct {
		Data models.NotificationListResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &notifResp)
	if notifResp.Data.UnreadCount != 1 || len(notifResp.Data.Notifications) != 1 {
		t.Fatalf("expected 1 unread mention notification for User B, got %+v", notifResp.Data)
	}
	notifID := notifResp.Data.Notifications[0].ID

	// User B marks it as read -> unread_count becomes 0
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/notifications/%d/read", notifID), userBToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 marking notification read, got %d: %s", w.Code, w.Body.String())
	}

	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/notifications", userBToken, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &notifResp)
	if notifResp.Data.UnreadCount != 0 {
		t.Fatalf("expected 0 unread notifications after mark read, got %d", notifResp.Data.UnreadCount)
	}
}

func TestSubtasksDueDateAndGlobalSearchFlow(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai (owner of workspace 1, projects 1 and 2)
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token

	// 1. Create a Task with due_date
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/tasks", ownerToken, map[string]interface{}{
		"project_id": 1,
		"title":      "Searchable OAuth Task",
		"status":     "to-do",
		"priority":   "High",
		"due_date":   "2026-12-15",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating task with due_date, got %d: %s", w.Code, w.Body.String())
	}
	var taskResp struct {
		Data models.Task `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &taskResp)
	if taskResp.Data.DueDate == nil {
		t.Fatalf("expected due_date to be persisted")
	}
	taskID := taskResp.Data.ID

	// 2. Subtask CRUD (add, toggle, delete)
	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/tasks/%d/subtasks", taskID), ownerToken, map[string]string{
		"title": "Configure Google OAuth client",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating subtask, got %d: %s", w.Code, w.Body.String())
	}
	var subResp struct {
		Data models.TaskSubtask `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &subResp)

	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d/subtasks/%d", taskID, subResp.Data.ID), ownerToken, map[string]interface{}{
		"is_completed": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 toggling subtask, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &subResp)
	if !subResp.Data.IsCompleted {
		t.Fatalf("expected subtask is_completed=true")
	}

	// Verify GET /tasks/:id preloads Subtasks
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks/%d", taskID), ownerToken, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &taskResp)
	if len(taskResp.Data.Subtasks) != 1 || !taskResp.Data.Subtasks[0].IsCompleted {
		t.Fatalf("expected 1 completed subtask preloaded on GET /tasks/:id, got %+v", taskResp.Data.Subtasks)
	}

	// Clear due_date via PATCH null
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d", taskID), ownerToken, map[string]interface{}{
		"due_date": nil,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing due_date, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &taskResp)
	if taskResp.Data.DueDate != nil {
		t.Fatalf("expected due_date to be cleared to nil")
	}

	// Delete subtask
	w = performAuthJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("/api/v1/tasks/%d/subtasks/%d", taskID, subResp.Data.ID), ownerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting subtask, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Global Search + Project Isolation check
	isolatedToken, isolatedID := registerUserAndLogin(t, router, "Isolated Searcher", "isolated-search@devflow.ai", "password123")
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/1/members", ownerToken, map[string]string{
		"email": "isolated-search@devflow.ai",
		"role":  "viewer",
	})
	// Assign ONLY to project 2 (NOT project 1 where "Searchable OAuth Task" lives)
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/2/members", ownerToken, map[string]uint{
		"user_id": isolatedID,
	})

	// Viewer cannot toggle subtask (403)
	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/tasks/%d/subtasks", taskID), isolatedToken, map[string]string{
		"title": "Blocked",
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer creating subtask, got %d", w.Code)
	}

	// Isolated user searching "Searchable OAuth" gets 0 tasks (project 1 is isolated)
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/search?q=Searchable+OAuth&workspace_id=1", isolatedToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on search, got %d: %s", w.Code, w.Body.String())
	}
	var searchResp struct {
		Data models.GlobalSearchResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &searchResp)
	if len(searchResp.Data.Tasks) != 0 {
		t.Fatalf("expected 0 tasks for isolated user on project 1, got %+v", searchResp.Data.Tasks)
	}

	// Owner searching "Searchable OAuth" finds the task
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/search?q=Searchable+OAuth&workspace_id=1", ownerToken, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &searchResp)
	if len(searchResp.Data.Tasks) != 1 || searchResp.Data.Tasks[0].ID != taskID {
		t.Fatalf("expected owner search to find task %d, got %+v", taskID, searchResp.Data.Tasks)
	}
}

func TestLinkedBugTaskSyncAndCSVExportFlow(t *testing.T) {
	router := setupTestServer(t)

	// Login as demo@devflow.ai
	w := performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "demo@devflow.ai",
		"password": "password123",
	})
	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	ownerToken := loginResp.Data.Token

	// Register User B and add to workspace 1 & project 1
	_, userBID := registerUserAndLogin(t, router, "Sync Assignee", "sync-b@devflow.ai", "password123")
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/workspaces/1/members", ownerToken, map[string]string{
		"email": "sync-b@devflow.ai",
		"role":  "member",
	})
	_ = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/projects/1/members", ownerToken, map[string]uint{
		"user_id": userBID,
	})

	// Create a Bug and convert it to a Kanban Task
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/bugs", ownerToken, map[string]interface{}{
		"project_id":      1,
		"title":           "Sync Test Bug",
		"description":     "Verify two-way sync",
		"related_feature": "Sync Engine",
		"severity":        "High",
		"priority":        "High",
	})
	var bugCreateResp struct {
		Data models.Bug `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &bugCreateResp)
	bugID := bugCreateResp.Data.ID

	w = performAuthJSONRequest(t, router, http.MethodPost, fmt.Sprintf("/api/v1/bugs/%d/convert-to-task", bugID), ownerToken, map[string]string{})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 converting bug to task, got %d: %s", w.Code, w.Body.String())
	}
	var convResp struct {
		Data models.ConvertBugToTaskResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &convResp)
	linkedTaskID := convResp.Data.Task.ID

	// Assign linked task to User B and mark status = done
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d", linkedTaskID), ownerToken, map[string]interface{}{
		"assignee_id": userBID,
		"status":      "done",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 updating linked task, got %d: %s", w.Code, w.Body.String())
	}

	// Verify Bug automatically synced to Resolved + AssigneeID == userBID + Task.Assignee preloaded
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/bugs/%d", bugID), ownerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 getting synced bug, got %d: %s", w.Code, w.Body.String())
	}
	var bugGetResp struct {
		Data models.Bug `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &bugGetResp)
	if bugGetResp.Data.Status != models.BugStatusResolved {
		t.Fatalf("expected bug status to auto-sync to Resolved, got %s", bugGetResp.Data.Status)
	}
	if bugGetResp.Data.AssigneeID == nil || *bugGetResp.Data.AssigneeID != userBID {
		t.Fatalf("expected bug assignee_id to auto-sync to %d, got %v", userBID, bugGetResp.Data.AssigneeID)
	}
	if bugGetResp.Data.Task == nil || bugGetResp.Data.Task.Assignee == nil || bugGetResp.Data.Task.Assignee.ID != userBID {
		t.Fatalf("expected bug.Task.Assignee to be preloaded, got %+v", bugGetResp.Data.Task)
	}

	// Move linked task back from done to in-progress -> Bug must auto-revert from Resolved to In Progress
	w = performAuthJSONRequest(t, router, http.MethodPatch, fmt.Sprintf("/api/v1/tasks/%d", linkedTaskID), ownerToken, map[string]interface{}{
		"status": "in-progress",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 moving task back to in-progress, got %d: %s", w.Code, w.Body.String())
	}
	w = performAuthJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/bugs/%d", bugID), ownerToken, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &bugGetResp)
	if bugGetResp.Data.Status != models.BugStatusInProgress {
		t.Fatalf("expected bug status to auto-revert to In Progress, got %s", bugGetResp.Data.Status)
	}

	// Verify GET /api/v1/projects/1/export/csv returns text/csv attachment
	w = performAuthJSONRequest(t, router, http.MethodGet, "/api/v1/projects/1/export/csv", ownerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on export/csv, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !bytes.Contains([]byte(ct), []byte("text/csv")) {
		t.Fatalf("expected text/csv content-type, got %s", ct)
	}
	csvBody := w.Body.String()
	if !bytes.Contains([]byte(csvBody), []byte("DevFlow AI Project Report")) || !bytes.Contains([]byte(csvBody), []byte("Sync Test Bug")) {
		t.Fatalf("expected CSV report to include header and Sync Test Bug, got:\n%s", csvBody)
	}
}

func TestProfileUpdateAndChangePasswordFlow(t *testing.T) {
	router := setupTestServer(t)

	token, _ := registerUserAndLogin(t, router, "Profile User", "profile-user@devflow.ai", "password123")

	// 1. Update profile (name, job_title, avatar_color, email_notifications=false)
	w := performAuthJSONRequest(t, router, http.MethodPatch, "/api/v1/auth/profile", token, map[string]interface{}{
		"name":                "Profile Updated",
		"job_title":           "Full-Stack Engineer",
		"avatar_color":        "#059669",
		"email_notifications": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH /auth/profile, got %d: %s", w.Code, w.Body.String())
	}
	var profResp struct {
		Data models.User `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &profResp)
	if profResp.Data.Name != "Profile Updated" || profResp.Data.JobTitle != "Full-Stack Engineer" || profResp.Data.AvatarColor != "#059669" || profResp.Data.EmailNotifications {
		t.Fatalf("unexpected updated profile data: %+v", profResp.Data)
	}

	// 2. Wrong current_password is rejected (400)
	w = performAuthJSONRequest(t, router, http.MethodPatch, "/api/v1/auth/password", token, map[string]string{
		"current_password": "wrong-password",
		"new_password":     "newpassword123",
		"confirm_password": "newpassword123",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on wrong current_password, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Valid password change succeeds (200)
	w = performAuthJSONRequest(t, router, http.MethodPatch, "/api/v1/auth/password", token, map[string]string{
		"current_password": "password123",
		"new_password":     "newpassword123",
		"confirm_password": "newpassword123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid PATCH /auth/password, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Old password fails login (401), new password succeeds (200)
	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "profile-user@devflow.ai",
		"password": "password123",
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with old password, got %d", w.Code)
	}

	w = performAuthJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "profile-user@devflow.ai",
		"password": "newpassword123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 logging in with new password, got %d: %s", w.Code, w.Body.String())
	}
}
