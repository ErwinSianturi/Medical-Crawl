package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	dotEnvOnce sync.Once
	envMu      sync.Mutex
)

// AppConfig represents all centralized dynamic configurations for the Medical Article Crawler.
type AppConfig struct {
	// Server
	Port int    `json:"port"`
	Host string `json:"host"`

	// Directories
	WebDir    string `json:"web_dir"`
	OutputDir string `json:"output_dir"`
	DataDir   string `json:"data_dir"`
	ImagesDir string `json:"images_dir"`

	// Timezone
	Timezone string `json:"timezone"`

	// Crawler Engine Settings
	CrawlerWorkers           int           `json:"crawler_workers"`
	CrawlerDefaultLimit      int           `json:"crawler_default_limit"`
	CrawlerTimeout           time.Duration `json:"crawler_timeout"`
	CrawlerTimeoutSeconds    int           `json:"crawler_timeout_seconds"`
	DedupSimilarityThreshold float64       `json:"dedup_similarity_threshold"`

	// Scheduler / CRON
	CronArticlesPerSource int `json:"cron_articles_per_source"`
	CronDailyHour         int `json:"cron_daily_hour"`
	CronDailyMinute       int `json:"cron_daily_minute"`

	// Paraphrase LLM API
	ParaphraseEnabled        bool   `json:"paraphrase_enabled"`
	ParaphraseAPIKey         string `json:"-"`
	ParaphraseAPIKeySet      bool   `json:"paraphrase_api_key_set"`
	ParaphraseAPIURL         string `json:"paraphrase_api_url"`
	ParaphraseModel          string `json:"paraphrase_model"`
	ParaphraseTestLimit      int    `json:"paraphrase_test_limit"`
	ParaphraseTimeoutSeconds int    `json:"paraphrase_timeout_seconds"`
	ParaphraseWorkers        int    `json:"paraphrase_workers"`
	ParaphraseMaxRetries     int    `json:"paraphrase_max_retries"`

	// Stage 2: AI Image Generation API Settings (Cloudflare Workers AI)
	ImageGenEnabled        bool   `json:"image_gen_enabled"`
	ImageGenAPIKey         string `json:"-"`
	ImageGenAPIKeySet      bool   `json:"image_gen_api_key_set"`
	ImageGenAPIURL         string `json:"image_gen_api_url"`
	ImageGenTimeoutSeconds int    `json:"image_gen_timeout_seconds"`
	ImageGenWorkers        int    `json:"image_gen_workers"`
	ImageGenMaxRetries     int    `json:"image_gen_max_retries"`
	ImageGenTestLimit      int    `json:"image_gen_test_limit"`
}

// findDotEnvPath returns the absolute path to .env file, or creates ./.env if none found.
func findDotEnvPath() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ".env"
	}

	searchDirs := []string{
		cwd,
		filepath.Dir(cwd),
		filepath.Dir(filepath.Dir(cwd)),
	}

	for _, dir := range searchDirs {
		envPath := filepath.Join(dir, ".env")
		if info, err := os.Stat(envPath); err == nil && !info.IsDir() {
			return envPath
		}
	}

	return filepath.Join(cwd, ".env")
}

// LoadDotEnv searches and parses a .env file from the current directory or parent directories.
// Sets environment variables only if they are not already set in the active system environment.
func LoadDotEnv() {
	dotEnvOnce.Do(func() {
		envPath := findDotEnvPath()
		file, err := os.Open(envPath)
		if err != nil {
			return
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}

			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				val := strings.TrimSpace(parts[1])
				// Strip quotes if present
				if (strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"")) ||
					(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'")) {
					if len(val) >= 2 {
						val = val[1 : len(val)-1]
					}
				}
				// Only set if not already set in OS environment
				if _, exists := os.LookupEnv(key); !exists {
					_ = os.Setenv(key, val)
				}
			}
		}
	})
}

// SaveDotEnv updates or appends key-value pairs in the .env file and sets them in os.Environ.
func SaveDotEnv(updates map[string]string) error {
	envMu.Lock()
	defer envMu.Unlock()

	envPath := findDotEnvPath()
	var lines []string
	updatedKeys := make(map[string]bool)

	// Read existing lines if file exists
	if data, err := os.ReadFile(envPath); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(data)))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)

			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				parts := strings.SplitN(trimmed, "=", 2)
				if len(parts) == 2 {
					key := strings.TrimSpace(parts[0])
					if newVal, exists := updates[key]; exists {
						line = fmt.Sprintf("%s=%s", key, newVal)
						updatedKeys[key] = true
						_ = os.Setenv(key, newVal)
					}
				}
			}
			lines = append(lines, line)
		}
	}

	// Append any new keys that were not present in existing lines
	for k, v := range updates {
		if !updatedKeys[k] {
			lines = append(lines, fmt.Sprintf("%s=%s", k, v))
			_ = os.Setenv(k, v)
		}
	}

	output := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(envPath, []byte(output), 0644); err != nil {
		return fmt.Errorf("failed to write env file: %w", err)
	}

	return nil
}

// ResetDotEnvOnce allows re-running LoadDotEnv in test environments.
func ResetDotEnvOnce() {
	dotEnvOnce = sync.Once{}
}

// GetString retrieves an environment variable or returns defaultVal if empty.
func GetString(key, defaultVal string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return defaultVal
}

// GetInt retrieves an environment variable as an integer or returns defaultVal.
func GetInt(key string, defaultVal int) int {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

// GetBool retrieves an environment variable as a boolean or returns defaultVal.
func GetBool(key string, defaultVal bool) bool {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			return b
		}
	}
	return defaultVal
}

// GetFloat64 retrieves an environment variable as a float64 or returns defaultVal.
func GetFloat64(key string, defaultVal float64) float64 {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f
		}
	}
	return defaultVal
}

// GetDurationSeconds retrieves an environment variable as seconds and returns time.Duration.
// If sec <= 0, it returns 0 (representing unlimited / infinity timeout).
func GetDurationSeconds(key string, defaultSeconds int) time.Duration {
	sec := GetInt(key, defaultSeconds)
	if sec <= 0 {
		return 0
	}
	const maxSafeSec = 9000000000 // avoid int64 nanosecond overflow
	if sec > maxSafeSec {
		return 365 * 24 * time.Hour
	}
	return time.Duration(sec) * time.Second
}

// LoadAppConfig builds AppConfig from environment variables after ensuring .env is loaded.
func LoadAppConfig() AppConfig {
	LoadDotEnv()

	outputDir := GetString("OUTPUT_DIR", "output")
	dataDir := GetString("DATA_DIR", "data")
	imagesDir := GetString("IMAGES_DIR", GetString("GAMBAR_DIR", "gambar"))

	crawlerTimeoutSec := GetInt("CRAWLER_TIMEOUT_SECONDS", 0)
	apiKey := GetString("LLM_API_KEY", "")

	var crawlerTimeout time.Duration
	const maxSafeCrawlerSec = 9000000000
	if crawlerTimeoutSec <= 0 || crawlerTimeoutSec > maxSafeCrawlerSec {
		crawlerTimeout = 365 * 24 * time.Hour // effectively infinity
		crawlerTimeoutSec = 0
	} else {
		crawlerTimeout = time.Duration(crawlerTimeoutSec) * time.Second
	}

		imageGenAPIKey := GetString("IMAGE_GENERATION_API_KEY", "")
		imageGenAPIURL := GetString("IMAGE_GENERATION_API_URL", "")
		defaultImageGenEnabled := imageGenAPIKey != "" && imageGenAPIURL != ""

		return AppConfig{
			Port: GetInt("PORT", 8081),
			Host: GetString("HOST", "0.0.0.0"),

			WebDir:    GetString("WEB_DIR", "web"),
			OutputDir: outputDir,
			DataDir:   dataDir,
			ImagesDir: imagesDir,

			Timezone: GetString("TZ", "Asia/Jakarta"),

			CrawlerWorkers:           GetInt("CRAWLER_WORKERS", 3),
			CrawlerDefaultLimit:      GetInt("CRAWLER_DEFAULT_LIMIT", 20),
			CrawlerTimeout:           crawlerTimeout,
			CrawlerTimeoutSeconds:    crawlerTimeoutSec,
			DedupSimilarityThreshold: GetFloat64("DEDUP_THRESHOLD", GetFloat64("DEDUP_SIMILARITY_THRESHOLD", 0.85)),

			CronArticlesPerSource: GetInt("CRON_ARTICLES_PER_SOURCE", 100),
			CronDailyHour:         GetInt("CRON_DAILY_HOUR", 1),
			CronDailyMinute:       GetInt("CRON_DAILY_MINUTE", 0),

			ParaphraseEnabled:        GetBool("PARAPHRASE_ENABLED", true),
			ParaphraseAPIKey:         apiKey,
			ParaphraseAPIKeySet:      apiKey != "",
			ParaphraseAPIURL:         GetString("LLM_API_BASE", "https://litellm.pkc.pub/v1"),
			ParaphraseModel:          GetString("LLM_MODEL", "glm-5.3"),
			ParaphraseTestLimit:      GetInt("PARAPHRASE_TEST_LIMIT", 0),
			ParaphraseTimeoutSeconds: GetInt("PARAPHRASE_TIMEOUT_SECONDS", 0),
			ParaphraseWorkers:        1,
			ParaphraseMaxRetries:     GetInt("PARAPHRASE_MAX_RETRIES", 3),

			ImageGenEnabled:        GetBool("IMAGE_GENERATION_ENABLED", defaultImageGenEnabled),
			ImageGenAPIKey:         imageGenAPIKey,
			ImageGenAPIKeySet:      imageGenAPIKey != "",
			ImageGenAPIURL:         imageGenAPIURL,
			ImageGenTimeoutSeconds: GetInt("IMAGE_GENERATION_TIMEOUT_SECONDS", GetInt("IMAGE_GENERATION_TIMEOUT", 120)),
			ImageGenWorkers:        GetInt("IMAGE_GENERATION_WORKERS", 1),
			ImageGenMaxRetries:     GetInt("IMAGE_GENERATION_MAX_RETRIES", 3),
			ImageGenTestLimit:      GetInt("IMAGE_GENERATION_TEST_LIMIT", 0),
		}
}
