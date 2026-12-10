package crawler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"maps-scraper/pkg/crawler"
	"maps-scraper/pkg/model"
	"maps-scraper/pkg/paraphrase"
)

func TestParaphrasePipeline_5ArticlesStrict(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "paraphrase_pipeline_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	outputPath := filepath.Join(tempDir, "articles.json")

	// 1. Setup Mock LLM Server
	var apiCalls int32
	mockLLMServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callNum := atomic.AddInt32(&apiCalls, 1)

		var req paraphrase.ChatCompletionRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

		// Generate predictable paraphrased output
		paraphrasedTitle := fmt.Sprintf("Judul Hasil Parafrase #%d", callNum)
		paraphrasedContent := fmt.Sprintf("Paragraf pertama hasil parafrase artikel #%d.\n\nParagraf kedua hasil parafrase artikel #%d.", callNum, callNum)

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
				Content: fmt.Sprintf(`{"title": %q, "content": %q}`, paraphrasedTitle, paraphrasedContent),
			},
			FinishReason: "stop",
		})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer mockLLMServer.Close()

	// 2. Initialize Paraphrase Service with strict test limit of 5
	pCfg := paraphrase.Config{
		Enabled:   true,
		APIKey:    "sk-test-secret-key-12345",
		BaseURL:   mockLLMServer.URL,
		Model:     "gpt-4o-mini",
		Timeout:   5 * time.Second,
		TestLimit: 5,
	}
	pService := paraphrase.NewService(pCfg, nil)

	// 3. Initialize Storage & Processor
	storage, err := crawler.NewJSONStorage(outputPath, true)
	if err != nil {
		t.Fatalf("failed to create storage: %v", err)
	}

	procCfg := crawler.DefaultArticleProcessorConfig()
	procCfg.Paraphraser = pService
	proc := crawler.NewArticleProcessor(procCfg)

	ctx := context.Background()

	// 4. Feed 7 candidate articles to the pipeline (5 should succeed, 6th & 7th should be rejected by limit)
	candidateArticles := []model.Article{
		{
			ID:          "art_001",
			Title:       "Original Title 1: Gejala Diabetes Melitus",
			Category:    "Endokrinologi",
			Image:       "https://example.com/img1.jpg",
			Description: []string{"Teks asli paragraf 1 tentang diabetes.", "Teks asli paragraf 2 tentang pencegahan gula darah."},
			SourceURL:   "https://example.com/art-1",
			ScrapedAt:   "2026-09-09T14:00:00Z",
		},
		{
			ID:          "art_002",
			Title:       "Original Title 2: Tips Menjaga Kesehatan Jantung",
			Category:    "Kardiologi",
			Image:       "https://example.com/img2.jpg",
			Description: []string{"Teks asli paragraf 1 tentang serangan jantung.", "Teks asli paragraf 2 tentang olahraga teratur."},
			SourceURL:   "https://example.com/art-2",
			ScrapedAt:   "2026-09-09T14:01:00Z",
		},
		{
			ID:          "art_003",
			Title:       "Original Title 3: Panduan Nutrisi untuk Anak",
			Category:    "Pediatri",
			Image:       "https://example.com/img3.jpg",
			Description: []string{"Teks asli paragraf 1 tentang asupan gizi anak.", "Teks asli paragraf 2 tentang vitamin D dan kalsium."},
			SourceURL:   "https://example.com/art-3",
			ScrapedAt:   "2026-09-09T14:02:00Z",
		},
		{
			ID:          "art_004",
			Title:       "Original Title 4: Manfaat Olahraga Pagi Hari",
			Category:    "Kebugaran",
			Image:       "https://example.com/img4.jpg",
			Description: []string{"Teks asli paragraf 1 tentang manfaat lari pagi.", "Teks asli paragraf 2 tentang metabolisme tubuh."},
			SourceURL:   "https://example.com/art-4",
			ScrapedAt:   "2026-09-09T14:03:00Z",
		},
		{
			ID:          "art_005",
			Title:       "Original Title 5: Cara Mengatasi Stres Kerja",
			Category:    "Kesehatan Mental",
			Image:       "https://example.com/img5.jpg",
			Description: []string{"Teks asli paragraf 1 tentang stres di tempat kerja.", "Teks asli paragraf 2 tentang teknik relaksasi."},
			SourceURL:   "https://example.com/art-5",
			ScrapedAt:   "2026-09-09T14:04:00Z",
		},
		{
			ID:          "art_006",
			Title:       "Original Title 6: Gejala Anemia pada Remaja",
			Category:    "Hematologi",
			Image:       "https://example.com/img6.jpg",
			Description: []string{"Teks asli artikel ke-6 tentang anemia."},
			SourceURL:   "https://example.com/art-6",
			ScrapedAt:   "2026-09-09T14:05:00Z",
		},
		{
			ID:          "art_007",
			Title:       "Original Title 7: Pencegahan Demam Berdarah",
			Category:    "Penyakit Tropis",
			Image:       "https://example.com/img7.jpg",
			Description: []string{"Teks asli artikel ke-7 tentang DBD."},
			SourceURL:   "https://example.com/art-7",
			ScrapedAt:   "2026-09-09T14:06:00Z",
		},
	}

	savedCount := 0
	failedCount := 0

	for i, raw := range candidateArticles {
		processed, errProc := proc.Process(ctx, &raw, raw.SourceURL)
		if errProc != nil {
			failedCount++
			continue
		}

		if errSave := storage.Save(*processed); errSave != nil {
			t.Fatalf("Storage save failed for article #%d: %v", i+1, errSave)
		}
		savedCount++
	}

	_ = storage.Close()

	// 5. Verify API Call Limit
	if atomic.LoadInt32(&apiCalls) != 5 {
		t.Fatalf("Expected exactly 5 API calls, but got %d", apiCalls)
	}

	// 6. Verify Saved Counts
	if savedCount != 5 {
		t.Fatalf("Expected exactly 5 articles saved, got %d", savedCount)
	}
	if failedCount != 2 {
		t.Fatalf("Expected exactly 2 articles rejected (by limit), got %d", failedCount)
	}

	// 7. Verify Database Contents
	savedArticles, errRead := crawler.ReadArticlesJSON(outputPath)
	if errRead != nil {
		t.Fatalf("Failed to read saved articles: %v", errRead)
	}

	if len(savedArticles) != 5 {
		t.Fatalf("Expected 5 articles in DB, got %d", len(savedArticles))
	}

	for i, art := range savedArticles {
		// Title must be paraphrased
		if !strings.HasPrefix(art.Title, "Judul Hasil Parafrase") {
			t.Errorf("Article #%d: expected paraphrased title, got %q", i+1, art.Title)
		}

		// Content must be paraphrased
		descStr := strings.Join(art.Description, " ")
		if !strings.Contains(descStr, "hasil parafrase") {
			t.Errorf("Article #%d: expected paraphrased content, got %q", i+1, descStr)
		}

		// Metadata must be intact
		if art.Category == "" {
			t.Errorf("Article #%d: missing category", i+1)
		}
		if art.Image == "" {
			t.Errorf("Article #%d: missing image", i+1)
		}
		if art.SourceURL == "" {
			t.Errorf("Article #%d: missing source_url", i+1)
		}
		if art.ScrapedAt == "" {
			t.Errorf("Article #%d: missing scraped_at", i+1)
		}
	}

	// 8. Verify Schema Integrity
	validCount, errVerify := crawler.VerifyArticlesJSON(outputPath)
	if errVerify != nil {
		t.Fatalf("Schema verification failed: %v", errVerify)
	}
	if validCount != 5 {
		t.Fatalf("Schema verification returned %d valid articles, expected 5", validCount)
	}
}
