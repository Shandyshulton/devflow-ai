package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	AppEnv  string
	Port    string
	GinMode string

	// Database settings
	DBDriver   string // "postgres" or "sqlite"
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string
	SQLitePath string

	// JWT Authentication
	JWTSecret      string
	JWTExpiryHours int

	// CORS & Rate Limiting
	AllowedOrigins []string
	RateLimitRPS   float64
	RateLimitBurst int

	// AI Integration
	AIProvider string // "ollama", "openai", "gemini", or "auto"
	AIAPIKey   string
	AIModel    string
	AIBaseURL  string

	// Email (SMTP) & Frontend URL for Workspace Invitations
	SMTPHost       string
	SMTPPort       string
	SMTPUser       string
	SMTPPass       string
	SMTPFrom       string
	AppFrontendURL string
}

// Load reads .env (if present) and populates Config with sensible defaults.
func Load() *Config {
	_ = godotenv.Load()

	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	rps, err := strconv.ParseFloat(getEnv("RATE_LIMIT_RPS", "10"), 64)
	if err != nil || rps <= 0 {
		rps = 10
	}

	burst, err := strconv.Atoi(getEnv("RATE_LIMIT_BURST", "20"))
	if err != nil || burst <= 0 {
		burst = 20
	}

	jwtExpiry, err := strconv.Atoi(getEnv("JWT_EXPIRY_HOURS", "72"))
	if err != nil || jwtExpiry <= 0 {
		jwtExpiry = 72
	}

	return &Config{
		AppEnv:         getEnv("APP_ENV", "development"),
		Port:           getEnv("PORT", "8080"),
		GinMode:        getEnv("GIN_MODE", "debug"),
		DBDriver:       strings.ToLower(getEnv("DB_DRIVER", "postgres")),
		DBHost:         getEnv("DB_HOST", "localhost"),
		DBPort:         getEnv("DB_PORT", "5432"),
		DBUser:         getEnv("DB_USER", "devflow"),
		DBPassword:     getEnv("DB_PASSWORD", "devflow_secret"),
		DBName:         getEnv("DB_NAME", "devflow_ai"),
		DBSSLMode:      getEnv("DB_SSLMODE", "disable"),
		SQLitePath:     getEnv("SQLITE_PATH", "devflow.db"),
		JWTSecret:      getEnv("JWT_SECRET", "devflow-ai-dev-jwt-secret-change-me"),
		JWTExpiryHours: jwtExpiry,
		AllowedOrigins: origins,
		RateLimitRPS:   rps,
		RateLimitBurst: burst,
		AIProvider:     strings.ToLower(getEnv("AI_PROVIDER", "ollama")),
		AIAPIKey:       strings.TrimSpace(getEnv("AI_API_KEY", "")),
		AIModel:        getEnv("AI_MODEL", "qwen3.5:4b"),
		AIBaseURL:      strings.TrimSpace(getEnv("AI_BASE_URL", "http://localhost:11434/v1")),
		SMTPHost:       strings.TrimSpace(getEnv("SMTP_HOST", "")),
		SMTPPort:       strings.TrimSpace(getEnv("SMTP_PORT", "587")),
		SMTPUser:       strings.TrimSpace(getEnv("SMTP_USER", "")),
		SMTPPass:       strings.TrimSpace(getEnv("SMTP_PASS", "")),
		SMTPFrom:       strings.TrimSpace(getEnv("SMTP_FROM", "noreply@devflow.ai")),
		AppFrontendURL: strings.TrimRight(strings.TrimSpace(getEnv("APP_FRONTEND_URL", "http://localhost:5173")), "/"),
	}
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}
