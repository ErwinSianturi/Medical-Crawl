package paraphrase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"maps-scraper/pkg/model"
	"maps-scraper/pkg/paraphrase"
)

// Helper to create sample article
func createSampleArticle(id, title, sourceURL, category, image string, paragraphs []string) model.Article {
	return model.Article{
		ID:           id,
		Title:        title,
		Image:        image,
		Category:     category,
		Description:  paragraphs,
		SourceURL:    sourceURL,
		ScrapedAt:    "2026-09-09T14:00:00Z",
		CrawlSession: "Run #001",
		RunID:        "run_test",
	}
}

// Test 1: Test Limit - Exactly 5 articles processed, 6th article rejected with ErrTestLimitReached
func TestParaphraseLimit(t *testing.T) {
	var callCount int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&callCount, 1)
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Parafrase", "content": "Konten parafrase 1.\n\nKonten parafrase 2."}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "test-secret-key",
		BaseURL:   server.URL,
		Model:     "gpt-4o-mini",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}

	svc := paraphrase.NewService(cfg, nil)
	ctx := context.Background()

	// Process 5 articles
	for i := 1; i <= 5; i++ {
		art := createSampleArticle(
			string(rune('A'+i-1)),
			"Judul Asli "+string(rune('1'+i-1)),
			"https://example.com/art/"+string(rune('1'+i-1)),
			"Kesehatan",
			"https://example.com/img.jpg",
			[]string{"Paragraf asli satu.", "Paragraf asli dua."},
		)

		res, err := svc.ParaphraseArticle(ctx, &art)
		if err != nil {
			t.Fatalf("Expected success for article %d, got err: %v", i, err)
		}
		if res.Title != "Judul Parafrase" {
			t.Errorf("Expected paraphrased title, got %q", res.Title)
		}
	}

	if atomic.LoadInt32(&callCount) != 5 {
		t.Fatalf("Expected 5 API calls, got %d", callCount)
	}

	// 6th article MUST be rejected and NOT call API
	art6 := createSampleArticle("art6", "Judul Asli 6", "https://example.com/art/6", "Kesehatan", "img.jpg", []string{"Desc"})
	_, err := svc.ParaphraseArticle(ctx, &art6)
	if err == nil || err != paraphrase.ErrTestLimitReached {
		t.Fatalf("Expected ErrTestLimitReached on 6th article, got %v", err)
	}

	if atomic.LoadInt32(&callCount) != 5 {
		t.Errorf("API call count exceeded limit: got %d calls for limit 5", callCount)
	}
}

// Test 2 & Test 3: API Connection & API Authentication Header
func TestAPIConnectionAndAuth(t *testing.T) {
	var authHeader string
	var contentType string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		contentType = r.Header.Get("Content-Type")

		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Baru", "content": "Konten Baru"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "my-secret-key-12345",
		BaseURL:   server.URL,
		Model:     "gpt-4o-mini",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("1", "Judul", "https://example.com/1", "Kesehatan", "img.jpg", []string{"Deskripsi"})
	_, err := svc.ParaphraseArticle(context.Background(), &art)
	if err != nil {
		t.Fatalf("ParaphraseArticle failed: %v", err)
	}

	if authHeader != "Bearer my-secret-key-12345" {
		t.Errorf("Expected Authorization header 'Bearer my-secret-key-12345', got %q", authHeader)
	}
	if !strings.Contains(contentType, "application/json") {
		t.Errorf("Expected Content-Type application/json, got %q", contentType)
	}
}

// Test 4, 5, 6: Title & Content Updated, Metadata Strictly Preserved
func TestTitleContentAndMetadataPreservation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Mengenal Gejala Awal Penyakit Jantung", "content": "Penyakit kardiovaskular adalah penyebab utama kematian secara global.\n\nLangkah pencegahan dini mencakup pola makan sehat dan olahraga teratur."}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "test-key",
		BaseURL:   server.URL,
		Model:     "gpt-4o-mini",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}

	svc := paraphrase.NewService(cfg, nil)

	original := createSampleArticle(
		"art_123456789abc",
		"Ini Judul Lama Yang Mau Diubah",
		"https://www.halodoc.com/artikel/gejala-jantung-original",
		"Kesehatan Jantung",
		"https://www.halodoc.com/images/jantung.jpg",
		[]string{"Ini teks lama paragraf 1", "Ini teks lama paragraf 2"},
	)

	result, err := svc.ParaphraseArticle(context.Background(), &original)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Test 4: Title updated
	if result.Title != "Mengenal Gejala Awal Penyakit Jantung" {
		t.Errorf("Expected updated title, got %q", result.Title)
	}

	// Test 5: Content updated
	if len(result.Description) != 2 {
		t.Fatalf("Expected 2 paragraphs in content, got %d: %v", len(result.Description), result.Description)
	}
	if !strings.Contains(result.Description[0], "Penyakit kardiovaskular") {
		t.Errorf("Expected paraphrased paragraph 1, got %q", result.Description[0])
	}

	// Test 6: Metadata must be identical
	if result.ID != original.ID {
		t.Errorf("Metadata ID changed: expected %q, got %q", original.ID, result.ID)
	}
	if result.Category != original.Category {
		t.Errorf("Metadata Category changed: expected %q, got %q", original.Category, result.Category)
	}
	if result.Image != original.Image {
		t.Errorf("Metadata Image changed: expected %q, got %q", original.Image, result.Image)
	}
	if result.SourceURL != original.SourceURL {
		t.Errorf("Metadata SourceURL changed: expected %q, got %q", original.SourceURL, result.SourceURL)
	}
	if result.ScrapedAt != original.ScrapedAt {
		t.Errorf("Metadata ScrapedAt changed: expected %q, got %q", original.ScrapedAt, result.ScrapedAt)
	}
	if result.CrawlSession != original.CrawlSession {
		t.Errorf("Metadata CrawlSession changed: expected %q, got %q", original.CrawlSession, result.CrawlSession)
	}
	if result.RunID != original.RunID {
		t.Errorf("Metadata RunID changed: expected %q, got %q", original.RunID, result.RunID)
	}
}

// Test 7: API Failure Simulation (500 Server Error & Invalid JSON)
func TestAPIFailureHandling(t *testing.T) {
	// Case A: 500 Server Error
	server500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	}))
	defer server500.Close()

	cfg500 := paraphrase.Config{
		Enabled:   true,
		APIKey:    "test-key",
		BaseURL:   server500.URL,
		Model:     "gpt-4o-mini",
		Timeout:   2 * time.Second,
		TestLimit: 5,
	}

	svc500 := paraphrase.NewService(cfg500, nil)
	art := createSampleArticle("1", "Judul", "https://example.com/1", "Kesehatan", "img.jpg", []string{"Desc"})

	res, err := svc500.ParaphraseArticle(context.Background(), &art)
	if err == nil {
		t.Errorf("Expected error on HTTP 500, got nil and result: %v", res)
	}

	// Case B: Malformed JSON
	serverBadJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `This is plain text not valid JSON`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer serverBadJSON.Close()

	cfgBadJSON := paraphrase.Config{
		Enabled:   true,
		APIKey:    "test-key",
		BaseURL:   serverBadJSON.URL,
		Model:     "gpt-4o-mini",
		Timeout:   2 * time.Second,
		TestLimit: 5,
	}

	svcBadJSON := paraphrase.NewService(cfgBadJSON, nil)
	resBad, errBad := svcBadJSON.ParaphraseArticle(context.Background(), &art)
	if errBad == nil {
		t.Errorf("Expected error on malformed JSON response, got nil and result: %v", resBad)
	}
}

// Test 8: Duplicate Prevention - Same article URL or ID is not processed twice
func TestDuplicatePrevention(t *testing.T) {
	var callCount int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&callCount, 1)
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Baru", "content": "Konten Baru"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "test-key",
		BaseURL:   server.URL,
		Model:     "gpt-4o-mini",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("art_same", "Judul", "https://example.com/same-url", "Kesehatan", "img.jpg", []string{"Desc"})

	// First call -> Success
	_, err1 := svc.ParaphraseArticle(context.Background(), &art)
	if err1 != nil {
		t.Fatalf("First call failed: %v", err1)
	}

	// Second call with same ID & URL -> Skip with ErrAlreadyProcessed
	_, err2 := svc.ParaphraseArticle(context.Background(), &art)
	if err2 == nil || err2 != paraphrase.ErrAlreadyProcessed {
		t.Fatalf("Expected ErrAlreadyProcessed on duplicate article, got %v", err2)
	}

	if atomic.LoadInt32(&callCount) != 1 {
		t.Errorf("Expected only 1 API call, got %d", callCount)
	}
}

// Test 9: Config from Environment Variables
func TestConfigFromEnv(t *testing.T) {
	_ = os.Setenv("LLM_API_KEY", "env-secret-key-999")
	_ = os.Setenv("LLM_API_BASE", "https://custom-ai.example.com/v1")
	_ = os.Setenv("LLM_MODEL", "custom-model-v1")
	_ = os.Setenv("PARAPHRASE_TEST_LIMIT", "5")
	_ = os.Setenv("PARAPHRASE_TIMEOUT_SECONDS", "45")

	cfg := paraphrase.LoadConfigFromEnv()

	if cfg.APIKey != "env-secret-key-999" {
		t.Errorf("Expected APIKey 'env-secret-key-999', got %q", cfg.APIKey)
	}
	if cfg.BaseURL != "https://custom-ai.example.com/v1" {
		t.Errorf("Expected BaseURL 'https://custom-ai.example.com/v1', got %q", cfg.BaseURL)
	}
	if cfg.Model != "custom-model-v1" {
		t.Errorf("Expected Model 'custom-model-v1', got %q", cfg.Model)
	}
	if cfg.TestLimit != 5 {
		t.Errorf("Expected TestLimit 5, got %d", cfg.TestLimit)
	}
	if cfg.Timeout != 45*time.Second {
		t.Errorf("Expected Timeout 45s, got %v", cfg.Timeout)
	}
}

// Test 10: Gemini API Endpoint and Headers Compatibility
func TestGeminiCompatibility(t *testing.T) {
	var capturedPath string
	var capturedGoogleKey string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedGoogleKey = r.Header.Get("x-goog-api-key")

		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.GeminiGenerateResponse{}
		resp.Candidates = append(resp.Candidates, struct {
			Content struct {
				Parts []paraphrase.GeminiPart `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		}{
			Content: struct {
				Parts []paraphrase.GeminiPart `json:"parts"`
			}{
				Parts: []paraphrase.GeminiPart{
					{Text: `{"title": "Judul Gemini", "content": "Konten Gemini"}`},
				},
			},
			FinishReason: "STOP",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "AIzaSy-test-gemini-key",
		BaseURL:   server.URL,
		Model:     "gemini-1.5-flash",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("g1", "Judul Asli", "https://example.com/g1", "Kesehatan", "img.jpg", []string{"Deskripsi asli"})

	res, err := svc.ParaphraseArticle(context.Background(), &art)
	if err != nil {
		t.Fatalf("Gemini paraphrase failed: %v", err)
	}

	if res.Title != "Judul Gemini" {
		t.Errorf("Expected title 'Judul Gemini', got %q", res.Title)
	}
	if capturedPath != "/models/gemini-1.5-flash:generateContent" {
		t.Errorf("Expected endpoint path '/models/gemini-1.5-flash:generateContent', got %q", capturedPath)
	}
	if capturedGoogleKey != "AIzaSy-test-gemini-key" {
		t.Errorf("Expected x-goog-api-key header, got %q", capturedGoogleKey)
	}
}

// Test 11: 3 Parallel Workers with 6 Articles
func TestThreeParallelWorkers_6Articles(t *testing.T) {
	var activeCount int32
	var maxActive int32
	var totalCalls int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		currentActive := atomic.AddInt32(&activeCount, 1)
		atomic.AddInt32(&totalCalls, 1)

		for {
			oldMax := atomic.LoadInt32(&maxActive)
			if currentActive <= oldMax || atomic.CompareAndSwapInt32(&maxActive, oldMax, currentActive) {
				break
			}
		}

		time.Sleep(50 * time.Millisecond) // Simulate processing time
		atomic.AddInt32(&activeCount, -1)

		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Parallel", "content": "Konten Parallel"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    5 * time.Second,
		TestLimit:  10,
		Workers:    3,
		MaxRetries: 3,
	}

	svc := paraphrase.NewService(cfg, nil)

	articles := make([]*model.Article, 6)
	for i := 0; i < 6; i++ {
		art := createSampleArticle(
			fmt.Sprintf("art_%d", i+1),
			fmt.Sprintf("Judul Asli %d", i+1),
			fmt.Sprintf("https://example.com/art/%d", i+1),
			"Kesehatan",
			"img.jpg",
			[]string{"Deskripsi"},
		)
		articles[i] = &art
	}

	results, errs := svc.ParaphraseBatch(context.Background(), articles)

	if len(results) != 6 {
		t.Fatalf("Expected 6 results, got %d", len(results))
	}

	for i, err := range errs {
		if err != nil {
			t.Errorf("Article %d failed unexpectedly: %v", i+1, err)
		}
	}

	if atomic.LoadInt32(&totalCalls) != 6 {
		t.Errorf("Expected 6 API calls, got %d", totalCalls)
	}

	observedMax := atomic.LoadInt32(&maxActive)
	if observedMax > 3 {
		t.Errorf("Max active workers exceeded pool size! Expected <= 3, got %d", observedMax)
	}
}

// Test 12: Configurable Timeout (>60s simulation)
func TestConfigurableTimeout_GreaterThan60s(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond) // Simulated long response
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Timeout Test", "content": "Konten Timeout Test"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    180 * time.Second, // 3 minutes timeout
		TestLimit:  5,
		Workers:    3,
		MaxRetries: 3,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("t1", "Judul Timeout", "https://example.com/t1", "Kesehatan", "img.jpg", []string{"Desc"})

	res, err := svc.ParaphraseArticle(context.Background(), &art)
	if err != nil {
		t.Fatalf("Expected success with 180s timeout, got error: %v", err)
	}
	if res.Title != "Judul Timeout Test" {
		t.Errorf("Expected title 'Judul Timeout Test', got %q", res.Title)
	}
}

// Test 13: Automatic Retry with Exponential Backoff
func TestAutomaticRetry_ExponentialBackoff(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&attempts, 1)
		if current < 3 {
			http.Error(w, `{"error":"service unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Retry Success", "content": "Konten Retry Success"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    2 * time.Second,
		TestLimit:  5,
		Workers:    3,
		MaxRetries: 3,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("r1", "Judul Retry", "https://example.com/r1", "Kesehatan", "img.jpg", []string{"Desc"})

	res, err := svc.ParaphraseArticle(context.Background(), &art)
	if err != nil {
		t.Fatalf("Expected success on attempt 3 retry, got error: %v", err)
	}
	if res.Title != "Judul Retry Success" {
		t.Errorf("Expected title 'Judul Retry Success', got %q", res.Title)
	}
	if atomic.LoadInt32(&attempts) != 3 {
		t.Errorf("Expected exactly 3 attempts, got %d", attempts)
	}
}

// Test 14: Permanent Failure Handling (All Retries Fail)
func TestPermanentFailure_AllRetriesFail(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    2 * time.Second,
		TestLimit:  5,
		Workers:    3,
		MaxRetries: 3,
	}

	svc := paraphrase.NewService(cfg, nil)
	art := createSampleArticle("f1", "Judul Fail", "https://example.com/f1", "Kesehatan", "img.jpg", []string{"Desc"})

	_, err := svc.ParaphraseArticle(context.Background(), &art)
	if err == nil {
		t.Fatal("Expected error after all retries exhausted, got nil")
	}

	if atomic.LoadInt32(&attempts) != 3 {
		t.Errorf("Expected 3 retry attempts before permanent failure, got %d", attempts)
	}

	stats := svc.GetStats()
	if stats.TotalFailed != 1 {
		t.Errorf("Expected TotalFailed stats = 1, got %d", stats.TotalFailed)
	}
}

// Test 15: Worker Independence (Concurrent Failure)
func TestWorkerIndependence_ConcurrentFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req paraphrase.ChatCompletionRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

		userContent := ""
		if len(req.Messages) > 1 {
			userContent = req.Messages[1].Content
		}

		if strings.Contains(userContent, "FailArticle") {
			http.Error(w, `{"error":"server error"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Independence Success", "content": "Konten Independence Success"}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    2 * time.Second,
		TestLimit:  5,
		Workers:    3,
		MaxRetries: 3,
	}

	svc := paraphrase.NewService(cfg, nil)

	artFail := createSampleArticle("ind1", "FailArticle", "https://example.com/ind1", "Kesehatan", "img.jpg", []string{"Desc"})
	artSuccess1 := createSampleArticle("ind2", "SuccessArticle 1", "https://example.com/ind2", "Kesehatan", "img.jpg", []string{"Desc"})
	artSuccess2 := createSampleArticle("ind3", "SuccessArticle 2", "https://example.com/ind3", "Kesehatan", "img.jpg", []string{"Desc"})

	results, errs := svc.ParaphraseBatch(context.Background(), []*model.Article{&artFail, &artSuccess1, &artSuccess2})

	if errs[0] == nil {
		t.Errorf("Expected failure for FailArticle, got success")
	}
	if errs[1] != nil {
		t.Errorf("Expected success for SuccessArticle 1, got %v", errs[1])
	}
	if errs[2] != nil {
		t.Errorf("Expected success for SuccessArticle 2, got %v", errs[2])
	}

	if results[1] == nil || results[1].Title != "Judul Independence Success" {
		t.Errorf("Worker 2 result corrupted by Worker 1 failure")
	}
	if results[2] == nil || results[2].Title != "Judul Independence Success" {
		t.Errorf("Worker 3 result corrupted by Worker 1 failure")
	}
}

// Test 16: Cooldown after 5 consecutive 503 errors and then success on 6th attempt
func TestCooldown503_After5Occurrences(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&attempts, 1)
		if cur <= 5 {
			http.Error(w, `{"error":{"message":"The model is overloaded. Please try again later.","code":"503"}}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		resp := paraphrase.ChatCompletionResponse{}
		resp.Choices = append(resp.Choices, struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{
			Message: struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}{
				Role:    "assistant",
				Content: `{"title": "Judul Recovered After 503", "content": "Konten berhasil setelah cooldown."}`,
			},
			FinishReason: "stop",
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := paraphrase.Config{
		Enabled:    true,
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "gpt-4o-mini",
		Timeout:    5 * time.Second,
		TestLimit:  5,
		Workers:    1,
		MaxRetries: 3,
	}

	client := paraphrase.NewLLMClient(cfg, nil)
	client.SetCooldownDuration(100 * time.Millisecond) // Fast cooldown for test
	svc := paraphrase.NewService(cfg, client)

	art := createSampleArticle("c1", "Judul 503 Test", "https://example.com/c1", "Kesehatan", "img.jpg", []string{"Desc"})

	res, err := svc.ParaphraseArticle(context.Background(), &art)
	if err != nil {
		t.Fatalf("Expected success after 5x 503 cooldown and retry, got error: %v", err)
	}

	if res.Title != "Judul Recovered After 503" {
		t.Errorf("Expected title 'Judul Recovered After 503', got %q", res.Title)
	}

	if atomic.LoadInt32(&attempts) != 6 {
		t.Errorf("Expected 6 attempts (5 failed + 1 success), got %d", attempts)
	}

	if count := client.GetConsecutive503Count(); count != 0 {
		t.Errorf("Expected consecutive 503 count to reset to 0 on success, got %d", count)
	}
}

