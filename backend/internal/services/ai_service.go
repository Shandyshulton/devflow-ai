package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/config"
	"github.com/devflow-ai/backend/internal/models"
	"gorm.io/gorm"
)

var thinkTagRegex = regexp.MustCompile(`(?s)<think>.*?</think>`)

// AIService provides LLM-powered developer assistance (local Ollama by default,
// plus OpenAI-compatible and Gemini APIs), persistent project-scoped chat history,
// live project context injection, and graceful simulation fallback when offline.
type AIService struct {
	cfg        *config.Config
	db         *gorm.DB
	httpClient *http.Client
}

func NewAIService(cfg *config.Config, db *gorm.DB) *AIService {
	return &AIService{
		cfg: cfg,
		db:  db,
		httpClient: &http.Client{
			Timeout: 180 * time.Second, // Allow up to 3 minutes for local CPU/GPU Ollama inference
		},
	}
}

type liveProjectSnapshot struct {
	ProjectName string
	ProjectKey  string
	ActiveTasks []models.Task
	ActiveBugs  []models.Bug
}

// GetChatHistory returns persisted chat messages for a given project and user.
func (s *AIService) GetChatHistory(projectID, userID uint) ([]models.ChatMessage, error) {
	if projectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}

	messages := make([]models.ChatMessage, 0)
	if err := s.db.Where("project_id = ? AND user_id = ?", projectID, userID).
		Order("created_at ASC, id ASC").
		Find(&messages).Error; err != nil {
		return nil, err
	}
	return messages, nil
}

// ClearChatHistory deletes all persisted chat messages for a given project and user.
func (s *AIService) ClearChatHistory(projectID, userID uint) (int64, error) {
	if projectID == 0 {
		return 0, fmt.Errorf("%w: project_id is required", ErrValidation)
	}

	res := s.db.Where("project_id = ? AND user_id = ?", projectID, userID).
		Delete(&models.ChatMessage{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// Chat processes developer workflow questions, persists user/assistant turns,
// injects live project tasks & bugs from the database, and gracefully falls back
// to simulated responses if the local Ollama / external LLM server is unreachable.
func (s *AIService) Chat(ctx context.Context, userID uint, req models.AIChatRequest) (*models.AIChatResponse, error) {
	if req.ProjectID == 0 {
		return nil, fmt.Errorf("%w: project_id is required", ErrValidation)
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		return nil, fmt.Errorf("%w: message is required", ErrValidation)
	}

	var project models.Project
	if err := s.db.First(&project, req.ProjectID).Error; err != nil {
		return nil, fmt.Errorf("%w: project_id %d does not exist", ErrValidation, req.ProjectID)
	}

	userMsg := models.ChatMessage{
		ProjectID: req.ProjectID,
		UserID:    userID,
		Role:      models.ChatRoleUser,
		Content:   msg,
	}
	if err := s.db.Create(&userMsg).Error; err != nil {
		return nil, err
	}

	var snapshot *liveProjectSnapshot
	var formattedProjectCtx string
	if req.IncludeProjectContext {
		snap, err := s.loadProjectSnapshot(project)
		if err != nil {
			return nil, err
		}
		snapshot = snap
		formattedProjectCtx = formatSnapshotForPrompt(snap)
	}

	var reply, modelName string
	var isSimulated bool

	if s.shouldCallLiveLLM() {
		systemPrompt := `You are DevFlow AI Assistant, a Senior Software Engineer.
STRICT RULES:
1. Answer ONLY based on the items listed in LIVE PROJECT CONTEXT. Never invent, skip, or omit any item.
2. Tampilkan seluruh item dari daftar ACTIVE BUGS terlebih dahulu, baru kemudian tampilkan seluruh item dari daftar ACTIVE TASKS sesuai urutan yang sudah diberikan. Pertahankan urutan nomornya, dan tambahkan '— Alasan: <1 kalimat alasan teknis singkat>' di akhir setiap item.
3. Tulis jawaban dalam bahasa Indonesia yang natural, ringkas, dan terstruktur menggunakan paragraf yang rapi serta poin-poin bernomor (1., 2., 3.) atau tanda hubung (-).
4. DILARANG KERAS menggunakan simbol Markdown seperti tanda bintang ganda (**), tanda pagar (#, ##, ###), backtick (` + "`" + `), atau tabel bergaris pipa (|---|). Gunakan huruf kapital atau tanda titik dua (:) untuk judul bagian.
5. Gunakan struktur bagian persis seperti berikut:

A. PRIORITAS BUG AKTIF:
1. [Kode & Judul Bug] ([Severity], [Status]) — Alasan: [Penjelasan singkat dampaknya].

B. PRIORITAS TASK AKTIF:
1. [Judul Task] ([Priority], [Status]) — Alasan: [Penjelasan singkat dampaknya].`

		var userPromptBuilder strings.Builder
		if formattedProjectCtx != "" {
			userPromptBuilder.WriteString("=== LIVE PROJECT CONTEXT ===\n")
			userPromptBuilder.WriteString(formattedProjectCtx)
			userPromptBuilder.WriteString("=== END LIVE PROJECT CONTEXT ===\n\n")
		}
		if extra := strings.TrimSpace(req.Context); extra != "" {
			userPromptBuilder.WriteString("Additional Context:\n")
			userPromptBuilder.WriteString(extra)
			userPromptBuilder.WriteString("\n\n")
		}
		userPromptBuilder.WriteString("Question:\n")
		userPromptBuilder.WriteString(msg)
		userPrompt := userPromptBuilder.String()

		llmReply, err := s.callLLM(ctx, systemPrompt, userPrompt, false, 3000)
		if err != nil {
			logAIError(s.cfg.AIProvider, err)
			reply = simulateChatReply(msg, strings.TrimSpace(req.Context), snapshot)
			modelName = "simulated-devflow-v1"
			isSimulated = true
		} else {
			cleaned := stripThinkTags(llmReply)
			if cleaned == "" {
				cleaned = strings.TrimSpace(llmReply)
			}
			reply = cleaned
			modelName = s.resolvedModelName()
			isSimulated = false
		}
	} else {
		reply = simulateChatReply(msg, strings.TrimSpace(req.Context), snapshot)
		modelName = "simulated-devflow-v1"
		isSimulated = true
	}

	assistantMsg := models.ChatMessage{
		ProjectID:   req.ProjectID,
		UserID:      userID,
		Role:        models.ChatRoleAssistant,
		Content:     reply,
		Model:       modelName,
		IsSimulated: isSimulated,
	}
	if err := s.db.Create(&assistantMsg).Error; err != nil {
		return nil, err
	}

	return &models.AIChatResponse{
		Reply:       reply,
		Model:       modelName,
		IsSimulated: isSimulated,
	}, nil
}

// Breakdown decomposes a high-level requirement into structured SuggestedTask items.
// Gracefully falls back to simulated breakdown if Ollama / LLM server is unreachable.
func (s *AIService) Breakdown(ctx context.Context, req models.AIBreakdownRequest) ([]models.SuggestedTask, string, bool, error) {
	requirement := strings.TrimSpace(req.Requirement)
	if requirement == "" {
		return nil, "", false, fmt.Errorf("%w: requirement is required", ErrValidation)
	}

	if !s.shouldCallLiveLLM() {
		return simulateBreakdown(requirement), "simulated-devflow-v1", true, nil
	}

	systemPrompt := `You are a Senior Technical Lead decomposing a software requirement into 4 to 5 distinct, unique technical tasks.
STRICT RULES:
1. Cover these distinct technical layers across the 4–5 tasks:
   (1) Backend API endpoint & business logic
   (2) Data processing, validation, or file formatting
   (3) Frontend UI components & state integration
   (4) Automated testing (unit & integration tests)
2. Every task MUST have a unique, specific, concrete title and description. STRICTLY FORBIDDEN to repeat titles or use repetitive generic phrases such as "Penyederhanaan Fitur...".
3. Respond ONLY with valid JSON (no markdown fences, no commentary). Return a JSON object {"tasks": [...]} with each element having exact keys:
   - "title": concise, unique technical task title (max 100 chars)
   - "description": concrete technical implementation summary (1-2 sentences)
   - "priority": strictly one of "High", "Medium", or "Low"`

	raw, err := s.callLLM(ctx, systemPrompt, "Requirement:\n"+requirement, true, 2048)
	if err != nil {
		logAIError(s.cfg.AIProvider, err)
		return simulateBreakdown(requirement), "simulated-devflow-v1", true, nil
	}

	tasks, err := parseSuggestedTasksJSON(raw)
	if err != nil {
		log.Printf("[AI ERROR] Provider=%s Status=200 Err=%v Body=%s", s.cfg.AIProvider, err, truncateStr(raw, 400))
		return simulateBreakdown(requirement), "simulated-devflow-v1", true, nil
	}

	return tasks, s.resolvedModelName(), false, nil
}

// AnalyzeBug performs focused AI triage and root-cause analysis on a single Bug.
// Uses Ollama native /api/chat with think=false, format="json", and num_predict=500,
// falling back gracefully to deterministic analysis if Ollama is unreachable.
func (s *AIService) AnalyzeBug(ctx context.Context, bug models.Bug) (*models.BugAnalysisResponse, error) {
	if !s.shouldCallLiveLLM() {
		return simulateBugAnalysis(bug), nil
	}

	systemPrompt := `You are a Senior QA & Software Debugging Engineer.
Analyze ONLY the single bug provided in the prompt. Distinguish clearly between:
- Severity: technical impact on the system (data loss, crash, HTTP 500, security, or minor UI glitch).
- Priority: business and user urgency to fix immediately.

Respond strictly with a valid JSON object (no markdown, no extra text) matching this exact schema:
{
  "recommended_severity": "Critical | High | Medium | Low",
  "severity_reason": "1 kalimat alasan teknis tingkat keparahannya",
  "recommended_priority": "High | Medium | Low",
  "priority_reason": "1 kalimat alasan urgensi pengerjaannya",
  "root_cause": "Penjelasan singkat dugaan akar masalah teknis",
  "suggested_steps": [
    "Langkah perbaikan 1",
    "Langkah perbaikan 2",
    "Langkah perbaikan 3"
  ]
}`

	steps := strings.TrimSpace(bug.StepsToReproduce)
	if steps == "" {
		steps = "Not provided"
	}
	userPrompt := fmt.Sprintf(
		"Bug Code: %s\nTitle: %s\nRelated Feature: %s\nCurrent Status: %s\nCurrent Severity: %s\nDescription: %s\nSteps to Reproduce / Error Log: %s\nExpected Result: %s\nActual Result: %s",
		bug.BugCode, bug.Title, bug.RelatedFeature, bug.Status, bug.Severity,
		bug.Description, steps, bug.ExpectedResult, bug.ActualResult,
	)

	var raw string
	var err error
	if s.isOllamaProvider() {
		raw, err = s.callOllamaNative(ctx, systemPrompt, userPrompt, 500, true)
	} else {
		raw, err = s.callLLM(ctx, systemPrompt, userPrompt, true, 2048)
	}

	if err != nil {
		logAIError(s.cfg.AIProvider, err)
		return simulateBugAnalysis(bug), nil
	}

	parsed, err := parseBugAnalysisJSON(raw, bug)
	if err != nil {
		log.Printf("[AI ERROR] Provider=%s Status=200 Err=%v Body=%s", s.cfg.AIProvider, err, truncateStr(raw, 400))
		return simulateBugAnalysis(bug), nil
	}

	parsed.Model = s.resolvedModelName()
	parsed.IsSimulated = false
	return parsed, nil
}

func parseBugAnalysisJSON(raw string, bug models.Bug) (*models.BugAnalysisResponse, error) {
	cleaned := stripThinkTags(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```JSON")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	if start := strings.Index(cleaned, "{"); start != -1 {
		if end := strings.LastIndex(cleaned, "}"); end > start {
			cleaned = cleaned[start : end+1]
		}
	}

	var payload struct {
		RecommendedSeverity string   `json:"recommended_severity"`
		SeverityReason      string   `json:"severity_reason"`
		RecommendedPriority string   `json:"recommended_priority"`
		PriorityReason      string   `json:"priority_reason"`
		RootCause           string   `json:"root_cause"`
		SuggestedSteps      []string `json:"suggested_steps"`
	}
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		return nil, err
	}

	sev, ok := models.NormalizeBugSeverity(payload.RecommendedSeverity)
	if !ok {
		sev = bug.Severity
	}

	prio, ok := models.NormalizePriority(payload.RecommendedPriority)
	if !ok {
		prio = bug.Priority
	}

	reason := strings.TrimSpace(payload.SeverityReason)
	if reason == "" {
		reason = fmt.Sprintf("Severity %s reflects the defect's technical impact on %s.", sev, bug.RelatedFeature)
	}
	prioReason := strings.TrimSpace(payload.PriorityReason)
	if prioReason == "" {
		prioReason = fmt.Sprintf("Priority %s reflects user and business urgency for %s.", prio, bug.RelatedFeature)
	}
	rootCause := strings.TrimSpace(payload.RootCause)
	if rootCause == "" {
		return nil, fmt.Errorf("empty root_cause in JSON response")
	}

	steps := make([]string, 0, len(payload.SuggestedSteps))
	for _, st := range payload.SuggestedSteps {
		if trimmed := strings.TrimSpace(st); trimmed != "" {
			steps = append(steps, trimmed)
		}
	}
	if len(steps) == 0 {
		steps = []string{
			"Reproduce the issue in an isolated local or staging environment.",
			"Add a failing regression test covering the reported behavior.",
			"Patch the root cause and verify all tests pass.",
		}
	}

	return &models.BugAnalysisResponse{
		BugID:               bug.ID,
		BugCode:             bug.BugCode,
		RecommendedSeverity: sev,
		SeverityReason:      reason,
		RecommendedPriority: prio,
		PriorityReason:      prioReason,
		RootCause:           rootCause,
		SuggestedSteps:      steps,
	}, nil
}

func simulateBugAnalysis(bug models.Bug) *models.BugAnalysisResponse {
	sev := bug.Severity
	prio := bug.Priority
	lower := strings.ToLower(bug.Title + " " + bug.Description)
	if strings.Contains(lower, "500") || strings.Contains(lower, "crash") || strings.Contains(lower, "security") || strings.Contains(lower, "token") {
		if sev == models.BugSeverityLow || sev == models.BugSeverityMedium {
			sev = models.BugSeverityHigh
		}
		prio = models.PriorityHigh
	}

	return &models.BugAnalysisResponse{
		BugID:               bug.ID,
		BugCode:             bug.BugCode,
		RecommendedSeverity: sev,
		SeverityReason:      fmt.Sprintf("Dampak teknis langsung pada modul %s memengaruhi stabilitas sistem.", bug.RelatedFeature),
		RecommendedPriority: prio,
		PriorityReason:      fmt.Sprintf("Urgensi perbaikan pada %s menentukan kelancaran alur kerja pengguna.", bug.RelatedFeature),
		RootCause:           fmt.Sprintf("Validasi input atau penanganan state pada modul %s belum menangani kondisi tepi yang dilaporkan pada %s.", bug.RelatedFeature, bug.BugCode),
		SuggestedSteps: []string{
			fmt.Sprintf("Reproduksi %s berdasarkan langkah QA dan periksa log request/state terkait.", bug.BugCode),
			fmt.Sprintf("Tambahkan validasi/guard yang sesuai di layer %s dan buat unit test regresi.", bug.RelatedFeature),
			"Verifikasi hasil perbaikan sesuai Expected Result lalu perbarui status bug ke Resolved.",
		},
		Model:       "simulated-devflow-v1",
		IsSimulated: true,
	}
}

func (s *AIService) isOllamaProvider() bool {
	if s.cfg.AIProvider == "ollama" {
		return true
	}
	if s.cfg.AIProvider == "groq" || s.cfg.AIProvider == "openai" || s.cfg.AIProvider == "gemini" {
		return false
	}
	return isLocalEndpoint(s.cfg.AIBaseURL)
}

func (s *AIService) shouldCallLiveLLM() bool {
	if s.isOllamaProvider() {
		return strings.TrimSpace(s.cfg.AIBaseURL) != ""
	}
	return strings.TrimSpace(s.cfg.AIAPIKey) != ""
}

func (s *AIService) useOpenAICompatible() bool {
	if s.cfg.AIProvider == "groq" || s.cfg.AIProvider == "openai" {
		return true
	}
	if s.cfg.AIProvider == "gemini" {
		return false
	}
	if strings.TrimSpace(s.cfg.AIBaseURL) != "" {
		return true
	}
	return !strings.HasPrefix(strings.ToLower(s.cfg.AIModel), "gemini")
}

func (s *AIService) resolvedModelName() string {
	if strings.TrimSpace(s.cfg.AIModel) != "" {
		return strings.TrimSpace(s.cfg.AIModel)
	}
	if s.cfg.AIProvider == "groq" {
		return "llama-3.3-70b-versatile"
	}
	return "qwen3.5:4b"
}

func isLocalEndpoint(baseURL string) bool {
	lower := strings.ToLower(baseURL)
	return strings.Contains(lower, "localhost") || strings.Contains(lower, "127.0.0.1") || strings.Contains(lower, "11434")
}

func (s *AIService) callLLM(ctx context.Context, systemPrompt, userPrompt string, jsonMode bool, maxTokens int) (string, error) {
	if s.isOllamaProvider() {
		numPredict := 900
		if jsonMode {
			numPredict = 512
		}
		return s.callOllamaNative(ctx, systemPrompt, userPrompt, numPredict, jsonMode)
	}
	if s.useOpenAICompatible() {
		return s.callOpenAICompatible(ctx, systemPrompt, userPrompt, jsonMode, maxTokens)
	}
	return s.callGemini(ctx, systemPrompt, userPrompt, jsonMode)
}

func (s *AIService) callOllamaNative(ctx context.Context, systemPrompt, userPrompt string, numPredict int, jsonFormat bool) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(s.cfg.AIBaseURL), "/")
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	baseURL = strings.TrimSuffix(baseURL, "/v1")
	endpoint := baseURL + "/api/chat"

	payload := map[string]interface{}{
		"model": s.resolvedModelName(),
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"stream": false,
		"think":  false,
		"options": map[string]interface{}{
			"temperature": 0.3,
			"num_predict": numPredict,
		},
	}
	if jsonFormat {
		payload["format"] = "json"
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ollama API returned HTTP %d: %s", resp.StatusCode, truncateStr(string(respBody), 300))
	}

	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("invalid ollama response JSON: %w", err)
	}

	if strings.TrimSpace(parsed.Message.Content) == "" {
		return "", fmt.Errorf("ollama API returned empty message content")
	}

	return parsed.Message.Content, nil
}

type llmAPIError struct {
	Provider   string
	StatusCode int
	Body       string
	Err        error
}

func (e *llmAPIError) Error() string {
	return fmt.Sprintf("%s API error (status=%d): %v", e.Provider, e.StatusCode, e.Err)
}

func (e *llmAPIError) Unwrap() error {
	return e.Err
}

func logAIError(provider string, err error) {
	var apiErr *llmAPIError
	if errors.As(err, &apiErr) {
		log.Printf("[AI ERROR] Provider=%s Status=%d Err=%v Body=%s", apiErr.Provider, apiErr.StatusCode, apiErr.Err, apiErr.Body)
		return
	}
	log.Printf("[AI ERROR] Provider=%s Status=0 Err=%v Body=", provider, err)
}

func (s *AIService) callOpenAICompatible(ctx context.Context, systemPrompt, userPrompt string, jsonMode bool, maxTokens int) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(s.cfg.AIBaseURL), "/")
	baseURL = strings.TrimSuffix(baseURL, "/chat/completions")
	if s.cfg.AIProvider == "groq" && (baseURL == "" || isLocalEndpoint(baseURL)) {
		baseURL = "https://api.groq.com/openai/v1"
	} else if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"

	payload := map[string]interface{}{
		"model": s.resolvedModelName(),
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"stream":      false,
		"temperature": 0.3,
	}
	if maxTokens > 0 {
		payload["max_tokens"] = maxTokens
	}
	if jsonMode {
		payload["response_format"] = map[string]string{
			"type": "json_object",
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey := strings.TrimSpace(s.cfg.AIAPIKey); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", &llmAPIError{
			Provider: s.cfg.AIProvider,
			Err:      fmt.Errorf("request to %s failed: %w", endpoint, err),
		}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &llmAPIError{
			Provider:   s.cfg.AIProvider,
			StatusCode: resp.StatusCode,
			Body:       truncateStr(string(respBody), 500),
			Err:        fmt.Errorf("non-2xx response from %s", endpoint),
		}
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("invalid LLM response JSON: %w", err)
	}

	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("LLM API returned empty choices")
	}

	return parsed.Choices[0].Message.Content, nil
}

func (s *AIService) callGemini(ctx context.Context, systemPrompt, userPrompt string, jsonArrayMode bool) (string, error) {
	model := s.resolvedModelName()
	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", model)

	genConfig := map[string]interface{}{
		"temperature": 0.3,
	}
	if jsonArrayMode {
		genConfig["responseMimeType"] = "application/json"
	}

	payload := map[string]interface{}{
		"system_instruction": map[string]interface{}{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": []map[string]interface{}{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
		"generationConfig": genConfig,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", s.cfg.AIAPIKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gemini API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini API returned HTTP %d: %s", resp.StatusCode, truncateStr(string(respBody), 300))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("invalid gemini response JSON: %w", err)
	}

	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("gemini API returned empty candidates")
	}

	return parsed.Candidates[0].Content.Parts[0].Text, nil
}

func bugSeverityWeight(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical":
		return 1
	case "high":
		return 2
	case "medium":
		return 3
	case "low":
		return 4
	default:
		return 5
	}
}

func bugStatusWeight(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "open":
		return 1
	case "in progress", "in-progress":
		return 2
	default:
		return 3
	}
}

func taskPriorityWeight(priority string) int {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 4
	}
}

func taskStatusWeight(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "in progress", "in-progress":
		return 1
	case "to do", "todo":
		return 2
	default:
		return 3
	}
}

func (s *AIService) loadProjectSnapshot(project models.Project) (*liveProjectSnapshot, error) {
	var activeBugs []models.Bug
	if err := s.db.Where("project_id = ? AND LOWER(status) NOT IN ?", project.ID, []string{"resolved", "closed"}).
		Order("id ASC").
		Find(&activeBugs).Error; err != nil {
		return nil, err
	}

	sort.SliceStable(activeBugs, func(i, j int) bool {
		wi, wj := bugSeverityWeight(activeBugs[i].Severity), bugSeverityWeight(activeBugs[j].Severity)
		if wi != wj {
			return wi < wj
		}
		si, sj := bugStatusWeight(activeBugs[i].Status), bugStatusWeight(activeBugs[j].Status)
		if si != sj {
			return si < sj
		}
		return activeBugs[i].ID < activeBugs[j].ID
	})

	// Determine done column slugs for this project (is_done = true or standard done aliases)
	doneSlugs := map[string]bool{
		"done":       true,
		"resolved":   true,
		"production": true,
	}
	var dbDoneSlugs []string
	if err := s.db.Model(&models.BoardColumn{}).
		Where("project_id = ? AND is_done = ?", project.ID, true).
		Pluck("slug", &dbDoneSlugs).Error; err == nil {
		for _, sl := range dbDoneSlugs {
			doneSlugs[strings.ToLower(strings.TrimSpace(sl))] = true
		}
	}

	var allProjectTasks []models.Task
	if err := s.db.Where("project_id = ?", project.ID).
		Order("id ASC").
		Find(&allProjectTasks).Error; err != nil {
		return nil, err
	}

	activeTasks := make([]models.Task, 0, len(allProjectTasks))
	for _, t := range allProjectTasks {
		if !doneSlugs[strings.ToLower(strings.TrimSpace(t.Status))] {
			activeTasks = append(activeTasks, t)
		}
	}

	sort.SliceStable(activeTasks, func(i, j int) bool {
		pi, pj := taskPriorityWeight(activeTasks[i].Priority), taskPriorityWeight(activeTasks[j].Priority)
		if pi != pj {
			return pi < pj
		}
		si, sj := taskStatusWeight(activeTasks[i].Status), taskStatusWeight(activeTasks[j].Status)
		if si != sj {
			return si < sj
		}
		return activeTasks[i].ID < activeTasks[j].ID
	})

	return &liveProjectSnapshot{
		ProjectName: project.Name,
		ProjectKey:  project.Key,
		ActiveTasks: activeTasks,
		ActiveBugs:  activeBugs,
	}, nil
}

func formatSnapshotForPrompt(snap *liveProjectSnapshot) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Project: %s [%s]\n", snap.ProjectName, snap.ProjectKey))

	b.WriteString(fmt.Sprintf("\nACTIVE BUGS (Total %d, sorted by highest priority):\n", len(snap.ActiveBugs)))
	for i, bg := range snap.ActiveBugs {
		b.WriteString(fmt.Sprintf("%d. %s: %s (%s, %s)\n", i+1, bg.BugCode, bg.Title, bg.Severity, bg.Status))
	}

	b.WriteString(fmt.Sprintf("\nACTIVE TASKS (Total %d, sorted by highest priority):\n", len(snap.ActiveTasks)))
	for i, t := range snap.ActiveTasks {
		b.WriteString(fmt.Sprintf("%d. %s (%s, %s)\n", i+1, t.Title, t.Priority, t.Status))
	}
	return b.String()
}

func stripThinkTags(raw string) string {
	return strings.TrimSpace(thinkTagRegex.ReplaceAllString(raw, ""))
}

func cleanJSONPayload(raw string) string {
	cleaned := stripThinkTags(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```JSON")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	if start := strings.Index(cleaned, "["); start != -1 {
		if end := strings.LastIndex(cleaned, "]"); end > start {
			cleaned = cleaned[start : end+1]
		}
	}
	return cleaned
}

func parseSuggestedTasksJSON(raw string) ([]models.SuggestedTask, error) {
	cleaned := stripThinkTags(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```JSON")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var items []models.SuggestedTask

	// Support both {"tasks": [...]} (from json_object mode) and raw [...] arrays
	if strings.HasPrefix(cleaned, "{") || (strings.Contains(cleaned, "\"tasks\"") && !strings.HasPrefix(cleaned, "[")) {
		objStr := cleaned
		if start := strings.Index(objStr, "{"); start != -1 {
			if end := strings.LastIndex(objStr, "}"); end > start {
				objStr = objStr[start : end+1]
			}
		}
		var wrapper struct {
			Tasks []models.SuggestedTask `json:"tasks"`
		}
		if err := json.Unmarshal([]byte(objStr), &wrapper); err == nil && len(wrapper.Tasks) > 0 {
			items = wrapper.Tasks
		}
	}

	if len(items) == 0 {
		arrStr := cleaned
		if start := strings.Index(arrStr, "["); start != -1 {
			if end := strings.LastIndex(arrStr, "]"); end > start {
				arrStr = arrStr[start : end+1]
			}
		}
		if err := json.Unmarshal([]byte(arrStr), &items); err != nil {
			return nil, err
		}
	}

	result := make([]models.SuggestedTask, 0, len(items))
	for _, it := range items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		prio, ok := models.NormalizePriority(it.Priority)
		if !ok {
			prio = models.PriorityMedium
		}
		result = append(result, models.SuggestedTask{
			Title:       title,
			Description: strings.TrimSpace(it.Description),
			Priority:    prio,
		})
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("no valid tasks returned in JSON array")
	}
	return result, nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// ============================================================================
// Simulated Fallback Engine (Active when Ollama / LLM server is offline)
// ============================================================================

type simChatRule struct {
	pattern *regexp.Regexp
	reply   string
}

var chatRules = []simChatRule{
	{
		pattern: regexp.MustCompile(`(?i)\b(hello|hi|hey|halo|hai|greet)\b`),
		reply:   "Hello! I'm the DevFlow AI Assistant (Simulated Mode). I can help you plan engineering sprints, prioritize tasks, triage bugs, and break down feature requirements into actionable work items.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(priorit|urgent|important|order|rank|prioritas)\b`),
		reply:   "Recommended technical prioritization strategy (MoSCoW + Risk-First):\n\n1. High Priority — Blocking defects (Critical/High severity), authentication/security boundaries, and core data models.\n2. Medium Priority — Primary CRUD endpoints, core UI workflows, and validation logic.\n3. Low Priority — UI polish, secondary refactors, CI/CD optimizations, and OpenAPI docs.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(bug|fix|defect|issue|error|debug)\b`),
		reply:   "Structured Bug Triage & Resolution Workflow:\n\n1. Isolate & Reproduce: Confirm exact steps to reproduce and capture payloads.\n2. Regression Test First: Write a failing unit or integration test reproducing the defect.\n3. Root-Cause Fix: Patch validation/business logic at the service boundary.\n4. Verify & Close: Run full test suite and transition bug status to Resolved.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(breakdown|break.?down|decompos|split|requirement|pecah)\b`),
		reply:   "To decompose a requirement effectively:\n\n1. Data Layer: Define schema, indexes, and migration scripts (High).\n2. Backend API: Build service validation, endpoints, and error handling (High).\n3. Frontend Integration: Build state management, forms, loading/error states (Medium).\n4. Quality & Docs: Add unit/integration tests and update API documentation (Low).",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(plan|planning|sprint|iteration|roadmap|architecture|arsitektur)\b`),
		reply:   "Sprint Execution Checklist:\n\n1. Lock API contracts and database models early.\n2. Limit Work-In-Progress (WIP): keep <= 2–3 tasks in 'In Progress' per developer.\n3. Triage 'Open' High/Critical bugs before picking up Low-priority enhancements.\n4. Review completion percentage on the Dashboard daily.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(test|testing|unit test|coverage|qa)\b`),
		reply:   "Testing Strategy Recommendations:\n\n• Service Layer: Unit test business rules, status normalization, and validation edge cases.\n• HTTP Layer: Integration test status codes (200, 201, 400, 401, 404) against an isolated test DB.\n• Target 75–85% coverage on core packages.",
	},
}

func simulateChatReply(message, extraCtx string, snap *liveProjectSnapshot) string {
	var baseReply string
	for _, r := range chatRules {
		if r.pattern.MatchString(message) {
			baseReply = r.reply
			break
		}
	}

	if baseReply == "" {
		baseReply = "Here is a structured engineering recommendation based on your prompt:\n\n" +
			"1. Clarify acceptance criteria and edge cases before coding.\n" +
			"2. Break work into small tasks (< 1 day each) across Schema, API, UI, and Tests.\n" +
			"3. Prioritize High-impact / blocking items first."
	}

	if snap != nil {
		var ctxSummary strings.Builder
		ctxSummary.WriteString(fmt.Sprintf("\n\n📊 Live Project Context — %s [%s]:\n", snap.ProjectName, snap.ProjectKey))
		ctxSummary.WriteString(fmt.Sprintf("• Active Bugs (%d):\n", len(snap.ActiveBugs)))
		for _, bg := range snap.ActiveBugs {
			ctxSummary.WriteString(fmt.Sprintf("  - %s (%s severity, %s): %s\n", bg.BugCode, bg.Severity, bg.Status, bg.Title))
		}
		ctxSummary.WriteString(fmt.Sprintf("• Active Tasks (%d):\n", len(snap.ActiveTasks)))
		for _, t := range snap.ActiveTasks {
			ctxSummary.WriteString(fmt.Sprintf("  - [%s | %s] %s\n", t.Priority, t.Status, t.Title))
		}
		baseReply += ctxSummary.String()
	}

	if extraCtx != "" {
		baseReply += fmt.Sprintf("\n[Additional Context: %s]", truncateStr(extraCtx, 160))
	}
	return baseReply
}

type simBreakdownRule struct {
	pattern *regexp.Regexp
	tasks   []models.SuggestedTask
}

var breakdownRules = []simBreakdownRule{
	{
		pattern: regexp.MustCompile(`(?i)\b(auth|login|sign.?in|register|password|jwt|oauth|account|autentikasi)\b`),
		tasks: []models.SuggestedTask{
			{Title: "Design user & session database schema", Description: "Create users and password_reset_tokens tables with unique email index and bcrypt password hash storage.", Priority: models.PriorityHigh},
			{Title: "Implement user registration endpoint", Description: "Build POST /auth/register with email/password validation, duplicate checks, and secure password hashing.", Priority: models.PriorityHigh},
			{Title: "Implement JWT login & token refresh flow", Description: "Build POST /auth/login issuing signed access/refresh JWTs and proper 401 handling.", Priority: models.PriorityHigh},
			{Title: "Create authentication middleware", Description: "Add Gin middleware to verify Bearer tokens and inject authenticated user context into protected routes.", Priority: models.PriorityHigh},
			{Title: "Implement password reset workflow", Description: "Build forgot-password token generation and reset confirmation endpoints with expiration checks.", Priority: models.PriorityMedium},
			{Title: "Build login & registration UI forms", Description: "Implement client forms with inline field validation, loading states, and clear error feedback.", Priority: models.PriorityMedium},
			{Title: "Write auth unit and integration tests", Description: "Cover registration, invalid credentials, token expiry, and protected route authorization.", Priority: models.PriorityLow},
		},
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(dashboard|overview|summary|stat|metric|analytic|chart|laporan)\b`),
		tasks: []models.SuggestedTask{
			{Title: "Define dashboard metrics contract", Description: "Specify JSON schema for task totals, completion percentage, open bug counts, and recent activity.", Priority: models.PriorityHigh},
			{Title: "Implement dashboard summary aggregation API", Description: "Build GET /api/v1/dashboard/summary using indexed COUNT queries and recent tasks query.", Priority: models.PriorityHigh},
			{Title: "Build KPI stat card components", Description: "Create responsive cards displaying Total Tasks, Completed, In Progress, and Open Bugs.", Priority: models.PriorityMedium},
			{Title: "Implement dynamic project progress bar", Description: "Render accessible progress bar bound to live completion_percentage with 0-task and 100% clamping.", Priority: models.PriorityMedium},
			{Title: "Add recent tasks snapshot widget", Description: "Display the 5 most recent tasks with quick inline status and priority controls.", Priority: models.PriorityMedium},
			{Title: "Write tests for dashboard aggregation logic", Description: "Verify percentage rounding and empty database states in unit tests.", Priority: models.PriorityLow},
		},
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(bug|defect|issue|qa|triage|tracker)\b`),
		tasks: []models.SuggestedTask{
			{Title: "Create Bug database model and migrations", Description: "Define Bug entity with unique sequential BugCode (BUG-001), severity, priority, status, and QA fields.", Priority: models.PriorityHigh},
			{Title: "Implement sequential BUG-XXX generator", Description: "Generate collision-safe sequential bug codes inside a database transaction on creation.", Priority: models.PriorityHigh},
			{Title: "Build bug search, filter, and CRUD endpoints", Description: "Implement GET/POST/PUT/DELETE /api/v1/bugs supporting title/code search and status/severity/priority filters.", Priority: models.PriorityHigh},
			{Title: "Build QA bug reporting modal & detail view", Description: "Create validated form for steps to reproduce, expected vs actual results, and read/update detail modal.", Priority: models.PriorityMedium},
			{Title: "Add inline bug status updates", Description: "Allow instant Open, In Progress, and Resolved transitions synced with Dashboard open bug counter.", Priority: models.PriorityMedium},
			{Title: "Write integration tests for bug filters", Description: "Test search queries, severity filtering, and sequential bug code generation.", Priority: models.PriorityLow},
		},
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(payment|checkout|cart|order|billing|stripe|invoice|pembayaran|transaksi)\b`),
		tasks: []models.SuggestedTask{
			{Title: "Design orders and payment transactions schema", Description: "Model order items, currency amounts in integer minor units, and idempotent payment status tracking.", Priority: models.PriorityHigh},
			{Title: "Implement checkout session creation endpoint", Description: "Validate cart inventory, calculate totals server-side, and initialize payment intent.", Priority: models.PriorityHigh},
			{Title: "Implement webhook handler with signature verification", Description: "Process payment provider webhooks idempotently to transition order states safely.", Priority: models.PriorityHigh},
			{Title: "Build checkout UI and order confirmation view", Description: "Create multi-step checkout form with error recovery and payment status polling.", Priority: models.PriorityMedium},
			{Title: "Add receipt notification and audit logging", Description: "Record immutable payment state transitions and trigger order confirmation receipts.", Priority: models.PriorityLow},
		},
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(api|endpoint|rest|backend|server|service|database|golang|go)\b`),
		tasks: []models.SuggestedTask{
			{Title: "Scaffold clean backend architecture & config", Description: "Organize cmd/api and internal packages (config, models, database, services, handlers, middleware).", Priority: models.PriorityHigh},
			{Title: "Configure GORM PostgreSQL with SQLite fallback", Description: "Set up connection pooling, auto-migrations, and initial database seeder.", Priority: models.PriorityHigh},
			{Title: "Implement CORS, Tollbooth rate limiter, and JSON envelope", Description: "Standardize success/error JSON responses, panic recovery, and per-IP rate limiting.", Priority: models.PriorityHigh},
			{Title: "Build core REST v1 resource handlers", Description: "Implement validated CRUD and filter endpoints under /api/v1 with proper HTTP status codes.", Priority: models.PriorityMedium},
			{Title: "Containerize database & document environment variables", Description: "Provide docker-compose.yml for PostgreSQL and .env.example for quick onboarding.", Priority: models.PriorityLow},
		},
	},
}

func simulateBreakdown(requirement string) []models.SuggestedTask {
	for _, r := range breakdownRules {
		if r.pattern.MatchString(requirement) {
			out := make([]models.SuggestedTask, len(r.tasks))
			copy(out, r.tasks)
			return out
		}
	}

	shortReq := truncateStr(requirement, 80)
	return []models.SuggestedTask{
		{
			Title:       "Define data model & API contract",
			Description: fmt.Sprintf("Specify database schema, validation constraints, and JSON payloads for: %s", shortReq),
			Priority:    models.PriorityHigh,
		},
		{
			Title:       "Implement backend service & persistence logic",
			Description: "Build GORM repository/service methods with transaction safety and input normalization.",
			Priority:    models.PriorityHigh,
		},
		{
			Title:       "Expose REST API endpoints & validation",
			Description: "Create Gin route handlers with query filtering, error mapping, and standard JSON responses.",
			Priority:    models.PriorityHigh,
		},
		{
			Title:       "Build frontend UI components & state integration",
			Description: "Implement interactive views, forms, loading indicators, and empty/error states.",
			Priority:    models.PriorityMedium,
		},
		{
			Title:       "Write unit & integration tests",
			Description: "Verify happy paths, validation errors, and edge cases across service and HTTP layers.",
			Priority:    models.PriorityMedium,
		},
		{
			Title:       "Update API documentation & release notes",
			Description: "Document request/response examples, query parameters, and configuration changes.",
			Priority:    models.PriorityLow,
		},
	}
}

type onboardingTaskItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
}

// OnboardingSetup creates the initial workspace, project, Kanban columns, and 5-7 AI/fallback starter tasks.
func (s *AIService) OnboardingSetup(ctx context.Context, userID uint, req models.OnboardingSetupRequest) (*models.OnboardingSetupResponse, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	wsName := strings.TrimSpace(req.WorkspaceName)
	if wsName == "" {
		wsName = fmt.Sprintf("%s's Workspace", user.Name)
	}
	projName := strings.TrimSpace(req.ProjectName)
	if projName == "" {
		return nil, fmt.Errorf("%w: project_name is required", ErrValidation)
	}

	templateID := mapOnboardingWorkflowTemplate(req.WorkflowTemplate)
	tplSvc := NewTemplateService(s.db)
	var selectedTemplate models.KanbanTemplate
	for _, tpl := range tplSvc.ListTemplates() {
		if tpl.ID == templateID {
			selectedTemplate = tpl
			break
		}
	}
	if len(selectedTemplate.Columns) == 0 {
		selectedTemplate.Columns = []models.TemplateColumnDef{
			{Name: "To Do", Slug: "to-do", Position: 0, IsDone: false},
			{Name: "In Progress", Slug: "in-progress", Position: 1, IsDone: false},
			{Name: "Done", Slug: "done", Position: 2, IsDone: true},
		}
	}

	projKey := s.allocateUniqueProjectKey(projName)
	var ws models.Workspace
	var proj models.Project

	err := s.db.Transaction(func(tx *gorm.DB) error {
		ws = models.Workspace{
			Name:        wsName,
			Description: fmt.Sprintf("Personalized workspace (%s)", strings.TrimSpace(req.UserRoleFocus)),
			OwnerID:     userID,
			Visibility:  models.WorkspaceVisibilityPrivate,
			InviteCode:  models.GenerateRandomHexCode(12),
		}
		if err := tx.Create(&ws).Error; err != nil {
			return err
		}

		if err := tx.Create(&models.WorkspaceMember{
			WorkspaceID: ws.ID,
			UserID:      userID,
			Role:        models.WorkspaceRoleOwner,
			JoinedAt:    time.Now().UTC(),
		}).Error; err != nil {
			return err
		}

		proj = models.Project{
			WorkspaceID: ws.ID,
			Name:        projName,
			Description: strings.TrimSpace(req.ProjectGoal),
			Key:         projKey,
			OwnerID:     userID,
		}
		if err := tx.Create(&proj).Error; err != nil {
			return err
		}

		if err := tx.Create(&models.ProjectMember{
			ProjectID: proj.ID,
			UserID:    userID,
			AddedBy:   userID,
		}).Error; err != nil {
			return err
		}

		for _, col := range selectedTemplate.Columns {
			if err := tx.Create(&models.BoardColumn{
				ProjectID: proj.ID,
				Name:      col.Name,
				Slug:      col.Slug,
				Position:  col.Position,
				IsDone:    col.IsDone,
			}).Error; err != nil {
				return err
			}
		}

		return tx.Model(&user).Update("has_completed_onboarding", true).Error
	})
	if err != nil {
		return nil, err
	}

	starterItems, modelName, aiGenerated := s.generateOnboardingStarterTasks(ctx, req, selectedTemplate.Columns)
	validSlugs := make(map[string]bool, len(selectedTemplate.Columns))
	for _, c := range selectedTemplate.Columns {
		validSlugs[c.Slug] = true
	}
	defaultSlug := selectedTemplate.Columns[0].Slug
	if len(selectedTemplate.Columns) > 1 && (defaultSlug == "backlog" || defaultSlug == "sprint-backlog") {
		defaultSlug = selectedTemplate.Columns[1].Slug
	}

	tasksCreated := 0
	for _, item := range starterItems {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(item.Status))
		if !validSlugs[status] {
			status = defaultSlug
		}
		prio := normalizeOnboardingPriority(item.Priority)
		task := models.Task{
			ProjectID:   proj.ID,
			Title:       truncateStr(title, 180),
			Description: strings.TrimSpace(item.Description),
			Status:      status,
			Priority:    prio,
			AssigneeID:  &userID,
		}
		if err := s.db.Create(&task).Error; err == nil {
			tasksCreated++
		}
	}

	return &models.OnboardingSetupResponse{
		Workspace: models.WorkspaceWithRole{
			ID:              ws.ID,
			Name:            ws.Name,
			Description:     ws.Description,
			OwnerID:         ws.OwnerID,
			Visibility:      ws.Visibility,
			InviteCode:      ws.InviteCode,
			CurrentUserRole: models.WorkspaceRoleOwner,
			CreatedAt:       ws.CreatedAt,
			UpdatedAt:       ws.UpdatedAt,
		},
		Project:      proj,
		TasksCreated: tasksCreated,
		AIGenerated:  aiGenerated,
		Model:        modelName,
	}, nil
}

func (s *AIService) allocateUniqueProjectKey(name string) string {
	base := deriveProjectKey(name)
	candidate := base
	for i := 0; i < 20; i++ {
		var count int64
		if err := s.db.Model(&models.Project{}).Where("UPPER(key) = ?", candidate).Count(&count).Error; err == nil && count == 0 {
			return candidate
		}
		suffix := models.GenerateRandomHexCode(2)
		if len(base) > 8 {
			candidate = strings.ToUpper(base[:8] + suffix)
		} else {
			candidate = strings.ToUpper(base + suffix)
		}
	}
	return strings.ToUpper(models.GenerateRandomHexCode(6))
}

func mapOnboardingWorkflowTemplate(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "scrum", "agile-sprint":
		return "agile-sprint"
	case "bug_triage", "bug-triage":
		return "bug-triage"
	default:
		return "software-dev"
	}
}

func normalizeOnboardingPriority(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "high":
		return models.PriorityHigh
	case "low":
		return models.PriorityLow
	default:
		return models.PriorityMedium
	}
}

func (s *AIService) generateOnboardingStarterTasks(
	ctx context.Context,
	req models.OnboardingSetupRequest,
	columns []models.TemplateColumnDef,
) ([]onboardingTaskItem, string, bool) {
	goal := strings.TrimSpace(req.ProjectGoal)
	colSlugs := make([]string, 0, len(columns))
	for _, c := range columns {
		if !c.IsDone {
			colSlugs = append(colSlugs, c.Slug)
		}
	}
	if len(colSlugs) == 0 {
		colSlugs = []string{columns[0].Slug}
	}

	if goal != "" && s.shouldCallLiveLLM() {
		systemPrompt := fmt.Sprintf(
			"You are DevFlow AI Onboarding Architect. Respond ONLY with valid JSON matching: "+
				`{"tasks":[{"title":"...","description":"...","priority":"High|Medium|Low","status":"%s"}]}. `+
				"Generate 5 to 7 concrete, non-duplicate starter tasks tailored to the project type, user role focus, and goal. "+
				"Use only these status slugs: %s.",
			colSlugs[0], strings.Join(colSlugs, ", "),
		)
		userPrompt := fmt.Sprintf(
			"Role Focus: %s\nProject Type: %s\nProject Name: %s\nProject Goal: %s",
			req.UserRoleFocus, req.ProjectType, req.ProjectName, goal,
		)

		raw, err := s.callLLM(ctx, systemPrompt, userPrompt, true, 2048)
		if err == nil {
			clean := cleanJSONPayload(raw)
			var parsed struct {
				Tasks []onboardingTaskItem `json:"tasks"`
			}
			if json.Unmarshal([]byte(clean), &parsed) == nil && len(parsed.Tasks) > 0 {
				return parsed.Tasks, s.resolvedModelName(), true
			}
			var arr []onboardingTaskItem
			if json.Unmarshal([]byte(clean), &arr) == nil && len(arr) > 0 {
				return arr, s.resolvedModelName(), true
			}
		}
	}

	return buildFallbackOnboardingTasks(req.ProjectType, goal, colSlugs), "devflow-onboarding-fallback", false
}

func buildFallbackOnboardingTasks(projectType, goal string, colSlugs []string) []onboardingTaskItem {
	firstCol := colSlugs[0]
	secondCol := firstCol
	if len(colSlugs) > 1 {
		secondCol = colSlugs[1]
	}
	goalNote := ""
	if goal != "" {
		goalNote = " — " + truncateStr(goal, 80)
	}

	switch strings.ToLower(strings.TrimSpace(projectType)) {
	case "mobile_app":
		return []onboardingTaskItem{
			{Title: "Design mobile navigation & screen architecture" + goalNote, Description: "Map primary user flows, tab navigation, and responsive layouts.", Priority: models.PriorityHigh, Status: secondCol},
			{Title: "Set up authentication & secure token storage", Description: "Implement login/register screens with secure local session persistence.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Build core API client & offline state caching", Description: "Connect mobile views to REST endpoints with retry and loading states.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Implement push notification & deep link handling", Description: "Configure notification permissions and route handlers.", Priority: models.PriorityMedium, Status: firstCol},
			{Title: "Run device UI & end-to-end smoke tests", Description: "Verify layouts, gestures, and API integration on target devices.", Priority: models.PriorityMedium, Status: firstCol},
		}
	case "backend_api":
		return []onboardingTaskItem{
			{Title: "Define database schema & domain models" + goalNote, Description: "Model core entities, indexes, and foreign-key constraints.", Priority: models.PriorityHigh, Status: secondCol},
			{Title: "Implement JWT authentication & RBAC middleware", Description: "Protect endpoints with role checks and rate limiting.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Build core service layer & CRUD endpoints", Description: "Add input validation, transaction safety, and structured JSON responses.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Add OpenAPI / Swagger documentation", Description: "Document request/response contracts and error codes.", Priority: models.PriorityMedium, Status: firstCol},
			{Title: "Write automated API integration tests", Description: "Cover happy paths, authorization failures, and edge cases.", Priority: models.PriorityMedium, Status: firstCol},
		}
	case "bug_tracker":
		return []onboardingTaskItem{
			{Title: "Configure severity & priority triage rules" + goalNote, Description: "Standardize Critical/High/Medium/Low criteria for incoming defects.", Priority: models.PriorityHigh, Status: secondCol},
			{Title: "Set up error log & reproduction checklist", Description: "Ensure every bug report captures environment, steps, and expected result.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Triage and reproduce top open defects", Description: "Verify root causes and link defects to engineering tasks.", Priority: models.PriorityMedium, Status: firstCol},
			{Title: "Build regression test suite for resolved bugs", Description: "Prevent recurring issues in authentication and core workflows.", Priority: models.PriorityMedium, Status: firstCol},
			{Title: "Review weekly defect resolution metrics", Description: "Track mean time to resolution and open critical count.", Priority: models.PriorityLow, Status: firstCol},
		}
	default: // web_app
		return []onboardingTaskItem{
			{Title: "Set up project architecture & core UI layout" + goalNote, Description: "Configure routing, theme tokens, and responsive navigation shell.", Priority: models.PriorityHigh, Status: secondCol},
			{Title: "Implement authentication & user session flow", Description: "Build sign-in, registration, and protected route guards.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Develop primary feature module & API integration", Description: "Connect frontend views to backend endpoints with optimistic updates.", Priority: models.PriorityHigh, Status: firstCol},
			{Title: "Add form validation, toast feedback & error states", Description: "Ensure graceful handling of loading, empty, and validation states.", Priority: models.PriorityMedium, Status: firstCol},
			{Title: "Write unit & integration tests before launch", Description: "Verify critical flows and run production build checks.", Priority: models.PriorityMedium, Status: firstCol},
		}
	}
}
