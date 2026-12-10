package imagegen

import (
	"strings"
	"time"

	"maps-scraper/pkg/config"
)

// Default configurations
const (
	DefaultTimeoutSeconds = 120
	DefaultWorkers        = 1
	DefaultMaxRetries     = 3
	DefaultOutputDir      = "gambar"
	DefaultTestLimit      = 0 // 0 = unlimited
)

// Config represents AI image generation API settings.
type Config struct {
	Enabled    bool          `json:"enabled"`
	APIKey     string        `json:"-"` // Never serialize API key in JSON logs
	APIURL     string        `json:"api_url"`
	Timeout    time.Duration `json:"timeout"`
	Workers    int           `json:"workers"`
	MaxRetries int           `json:"max_retries"`
	OutputDir  string        `json:"output_dir"`
	TestLimit  int           `json:"test_limit"`

	// LLM settings for Adaptive Prompt Builder
	LLMAPIKey string `json:"-"`
	LLMAPIURL string `json:"llm_api_url"`
	LLMModel  string `json:"llm_model"`
}

// LoadConfigFromEnv builds Config from environment variables, loading .env if needed.
func LoadConfigFromEnv() Config {
	appCfg := config.LoadAppConfig()

	apiURL := strings.TrimRight(appCfg.ImageGenAPIURL, "/")
	timeoutSec := appCfg.ImageGenTimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = DefaultTimeoutSeconds
	}

	workers := appCfg.ImageGenWorkers
	if workers <= 0 {
		workers = DefaultWorkers
	}

	maxRetries := appCfg.ImageGenMaxRetries
	if maxRetries <= 0 {
		maxRetries = DefaultMaxRetries
	}

	outputDir := appCfg.ImagesDir
	if outputDir == "" {
		outputDir = DefaultOutputDir
	}

	return Config{
		Enabled:    appCfg.ImageGenEnabled,
		APIKey:     appCfg.ImageGenAPIKey,
		APIURL:     apiURL,
		Timeout:    time.Duration(timeoutSec) * time.Second,
		Workers:    workers,
		MaxRetries: maxRetries,
		OutputDir:  outputDir,
		TestLimit:  appCfg.ImageGenTestLimit,

		LLMAPIKey: appCfg.ParaphraseAPIKey,
		LLMAPIURL: appCfg.ParaphraseAPIURL,
		LLMModel:  appCfg.ParaphraseModel,
	}
}
