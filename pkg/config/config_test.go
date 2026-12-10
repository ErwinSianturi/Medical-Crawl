package config_test

import (
	"os"
	"testing"
	"time"

	"maps-scraper/pkg/config"
)

func TestConfigGetters(t *testing.T) {
	// 1. GetString
	_ = os.Setenv("TEST_STR_KEY", "custom_val")
	defer os.Unsetenv("TEST_STR_KEY")
	if val := config.GetString("TEST_STR_KEY", "default"); val != "custom_val" {
		t.Errorf("expected 'custom_val', got %q", val)
	}
	if val := config.GetString("NON_EXISTENT_KEY", "default"); val != "default" {
		t.Errorf("expected 'default', got %q", val)
	}

	// 2. GetInt
	_ = os.Setenv("TEST_INT_KEY", "9090")
	defer os.Unsetenv("TEST_INT_KEY")
	if val := config.GetInt("TEST_INT_KEY", 8080); val != 9090 {
		t.Errorf("expected 9090, got %d", val)
	}
	if val := config.GetInt("NON_EXISTENT_INT", 8080); val != 8080 {
		t.Errorf("expected 8080, got %d", val)
	}

	// 3. GetBool
	_ = os.Setenv("TEST_BOOL_KEY", "false")
	defer os.Unsetenv("TEST_BOOL_KEY")
	if val := config.GetBool("TEST_BOOL_KEY", true); val != false {
		t.Errorf("expected false, got %v", val)
	}
	if val := config.GetBool("NON_EXISTENT_BOOL", true); val != true {
		t.Errorf("expected true, got %v", val)
	}

	// 4. GetFloat64
	_ = os.Setenv("TEST_FLOAT_KEY", "0.92")
	defer os.Unsetenv("TEST_FLOAT_KEY")
	if val := config.GetFloat64("TEST_FLOAT_KEY", 0.85); val != 0.92 {
		t.Errorf("expected 0.92, got %f", val)
	}

	// 5. GetDurationSeconds
	_ = os.Setenv("TEST_DUR_KEY", "120")
	defer os.Unsetenv("TEST_DUR_KEY")
	if val := config.GetDurationSeconds("TEST_DUR_KEY", 60); val != 120*time.Second {
		t.Errorf("expected 120s, got %v", val)
	}
}

func TestLoadAppConfig(t *testing.T) {
	_ = os.Setenv("PORT", "9999")
	_ = os.Setenv("HOST", "127.0.0.1")
	_ = os.Setenv("CRAWLER_WORKERS", "5")
	_ = os.Setenv("CRAWLER_DEFAULT_LIMIT", "50")
	defer func() {
		_ = os.Unsetenv("PORT")
		_ = os.Unsetenv("HOST")
		_ = os.Unsetenv("CRAWLER_WORKERS")
		_ = os.Unsetenv("CRAWLER_DEFAULT_LIMIT")
	}()

	cfg := config.LoadAppConfig()
	if cfg.Port != 9999 {
		t.Errorf("expected Port=9999, got %d", cfg.Port)
	}
	if cfg.Host != "127.0.0.1" {
		t.Errorf("expected Host='127.0.0.1', got %q", cfg.Host)
	}
	if cfg.CrawlerWorkers != 5 {
		t.Errorf("expected CrawlerWorkers=5, got %d", cfg.CrawlerWorkers)
	}
	if cfg.CrawlerDefaultLimit != 50 {
		t.Errorf("expected CrawlerDefaultLimit=50, got %d", cfg.CrawlerDefaultLimit)
	}
}
