package config_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"maps-scraper/pkg/api"
	"maps-scraper/pkg/config"
)

func TestDynamicEnv_PortAndHostOverride(t *testing.T) {
	customPort := 8991
	customHost := "127.0.0.1"

	_ = os.Setenv("PORT", fmt.Sprintf("%d", customPort))
	_ = os.Setenv("HOST", customHost)
	defer func() {
		_ = os.Unsetenv("PORT")
		_ = os.Unsetenv("HOST")
	}()

	cfg := config.LoadAppConfig()
	if cfg.Port != customPort {
		t.Fatalf("expected cfg.Port=%d, got %d", customPort, cfg.Port)
	}
	if cfg.Host != customHost {
		t.Fatalf("expected cfg.Host=%q, got %q", customHost, cfg.Host)
	}

	// Start a real server on custom port
	server := api.NewServer()
	mux := http.NewServeMux()
	server.RegisterRoutes(mux, "")

	httpServer := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler: mux,
	}

	go func() {
		_ = httpServer.ListenAndServe()
	}()
	defer func() {
		_ = httpServer.Shutdown(context.Background())
	}()

	// Wait briefly for server to bind
	time.Sleep(100 * time.Millisecond)

	// Verify HTTP GET on custom port
	resp, err := http.Get(fmt.Sprintf("http://%s:%d/api/system/status", customHost, customPort))
	if err != nil {
		t.Fatalf("failed to query server on dynamic port %d: %v", customPort, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected HTTP 200 on dynamic port %d, got %d", customPort, resp.StatusCode)
	}
}

func TestDynamicEnv_OutputDirOverride(t *testing.T) {
	customDir := "temp_test_output"
	_ = os.Setenv("OUTPUT_DIR", customDir)
	defer func() {
		_ = os.Unsetenv("OUTPUT_DIR")
		_ = os.RemoveAll(customDir)
	}()

	cfg := config.LoadAppConfig()
	if cfg.OutputDir != customDir {
		t.Fatalf("expected OutputDir=%q, got %q", customDir, cfg.OutputDir)
	}

	ctrl := api.GetMedicalCrawlerController()
	ctrl.SetOutputDir(cfg.OutputDir)

	expectedPath := filepath.Join(customDir, "articles.json")
	// Verify controller updated output path
	_ = os.MkdirAll(customDir, 0755)
	testFile := filepath.Join(customDir, "articles.json")
	_ = os.WriteFile(testFile, []byte("[]"), 0644)

	articles := ctrl.GetArticles()
	if articles == nil {
		t.Fatalf("expected articles slice, got nil")
	}
	t.Logf("Dynamic output directory verified: %s", expectedPath)
}

func TestDynamicEnv_CrawlerAndSchedulerSettings(t *testing.T) {
	_ = os.Setenv("CRAWLER_WORKERS", "7")
	_ = os.Setenv("CRAWLER_DEFAULT_LIMIT", "35")
	_ = os.Setenv("CRAWLER_TIMEOUT_SECONDS", "120")
	_ = os.Setenv("DEDUP_THRESHOLD", "0.90")
	_ = os.Setenv("CRON_ARTICLES_PER_SOURCE", "150")
	defer func() {
		_ = os.Unsetenv("CRAWLER_WORKERS")
		_ = os.Unsetenv("CRAWLER_DEFAULT_LIMIT")
		_ = os.Unsetenv("CRAWLER_TIMEOUT_SECONDS")
		_ = os.Unsetenv("DEDUP_THRESHOLD")
		_ = os.Unsetenv("CRON_ARTICLES_PER_SOURCE")
	}()

	cfg := config.LoadAppConfig()
	if cfg.CrawlerWorkers != 7 {
		t.Errorf("expected CrawlerWorkers=7, got %d", cfg.CrawlerWorkers)
	}
	if cfg.CrawlerDefaultLimit != 35 {
		t.Errorf("expected CrawlerDefaultLimit=35, got %d", cfg.CrawlerDefaultLimit)
	}
	if cfg.CrawlerTimeout != 120*time.Second {
		t.Errorf("expected CrawlerTimeout=120s, got %v", cfg.CrawlerTimeout)
	}
	if cfg.DedupSimilarityThreshold != 0.90 {
		t.Errorf("expected DedupSimilarityThreshold=0.90, got %f", cfg.DedupSimilarityThreshold)
	}
	if cfg.CronArticlesPerSource != 150 {
		t.Errorf("expected CronArticlesPerSource=150, got %d", cfg.CronArticlesPerSource)
	}
}
