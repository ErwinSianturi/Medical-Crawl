package paraphrase

import (
	"strings"
	"time"

	"maps-scraper/pkg/config"
)

// Default configurations (Google Gemini API defaults)
const (
	DefaultBaseURL        = "https://generativelanguage.googleapis.com/v1beta/openai"
	DefaultModel          = "glm-5.3"
	DefaultTimeoutSeconds = 0
	DefaultTestLimit      = 0 // 0 = unlimited
	DefaultWorkers        = 1
	DefaultMaxRetries     = 3
)

// Config represents LLM paraphrase API settings.
type Config struct {
	Enabled   bool          `json:"enabled"`
	APIKey    string        `json:"-"` // Never serialize API key in JSON logs
	BaseURL   string        `json:"base_url"`
	Model     string        `json:"model"`
	Timeout   time.Duration `json:"timeout"`
	TestLimit int           `json:"test_limit"`
	Workers   int           `json:"workers"`
	MaxRetries int          `json:"max_retries"`
}

// LoadDotEnv searches and parses a .env file from the current directory or parent directories.
// Delegates to centralized config.LoadDotEnv().
func LoadDotEnv() {
	config.LoadDotEnv()
}

// LoadConfigFromEnv builds Config from environment variables, loading .env if needed.
func LoadConfigFromEnv() Config {
	appCfg := config.LoadAppConfig()

	baseURL := strings.TrimRight(appCfg.ParaphraseAPIURL, "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}

	model := appCfg.ParaphraseModel
	if model == "" {
		model = DefaultModel
	}

	timeoutSec := appCfg.ParaphraseTimeoutSeconds
	if timeoutSec < 0 {
		timeoutSec = 0
	}

	testLimit := appCfg.ParaphraseTestLimit
	if testLimit < 0 {
		testLimit = 0
	}

	workers := 1

	maxRetries := appCfg.ParaphraseMaxRetries
	if maxRetries <= 0 {
		maxRetries = DefaultMaxRetries
	}

	return Config{
		Enabled:    appCfg.ParaphraseEnabled,
		APIKey:     appCfg.ParaphraseAPIKey,
		BaseURL:    baseURL,
		Model:      model,
		Timeout:    time.Duration(timeoutSec) * time.Second,
		TestLimit:  testLimit,
		Workers:    workers,
		MaxRetries: maxRetries,
	}
}
