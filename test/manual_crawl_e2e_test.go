package test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"maps-scraper/pkg/api"
	"maps-scraper/pkg/imagegen"
	"maps-scraper/pkg/model"
	"maps-scraper/pkg/paraphrase"
)

type mockFastParaphraser struct{}

func (m *mockFastParaphraser) IsEnabled() bool        { return true }
func (m *mockFastParaphraser) GetTestLimit() int     { return 0 }
func (m *mockFastParaphraser) CanProcessMore() bool  { return true }
func (m *mockFastParaphraser) ResetProcessedCount() {}
func (m *mockFastParaphraser) GetStats() paraphrase.ParaphraseStats {
	return paraphrase.ParaphraseStats{}
}
func (m *mockFastParaphraser) ParaphraseBatch(ctx context.Context, articles []*model.Article) ([]*model.Article, []error) {
	res := make([]*model.Article, len(articles))
	for i, a := range articles {
		r, _ := m.ParaphraseArticle(ctx, a)
		res[i] = r
	}
	return res, nil
}
func (m *mockFastParaphraser) ParaphraseArticleWithWorker(ctx context.Context, workerID int, art *model.Article) (*model.Article, error) {
	return m.ParaphraseArticle(ctx, art)
}
func (m *mockFastParaphraser) ParaphraseArticle(ctx context.Context, art *model.Article) (*model.Article, error) {
	if art == nil {
		return nil, nil
	}
	paraphrased := *art
	if !strings.HasPrefix(art.Title, "Langkah Efektif:") {
		paraphrased.Title = "Langkah Efektif: " + art.Title
	}
	return &paraphrased, nil
}

// generateMockJPEG generates a valid JPEG byte stream for test verification
func generateMockJPEG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	blue := color.RGBA{R: 35, G: 75, B: 125, A: 255}
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			img.Set(x, y, blue)
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	return buf.Bytes()
}

func TestE2E_ManualScrapingWithImageGenPipeline(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "manual_crawl_e2e")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	outPath := filepath.Join(tempDir, "articles.json")
	imgDir := filepath.Join(tempDir, "gambar")
	_ = os.MkdirAll(imgDir, 0755)

	receivedPrompts := make([]string, 0)

	// Spin up mock Image Generation server
	mockImgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload imagegen.RequestPayload
		_ = json.NewDecoder(r.Body).Decode(&payload)
		t.Logf("[MOCK API] Received ImageGen Request for prompt: %q", payload.Prompt)
		receivedPrompts = append(receivedPrompts, payload.Prompt)

		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(generateMockJPEG())
	}))
	defer mockImgServer.Close()

	// Configure ImageGenerator service
	imgCfg := imagegen.Config{
		Enabled:   true,
		APIKey:    "test-key",
		APIURL:    mockImgServer.URL,
		Timeout:   10 * time.Second,
		Workers:   1,
		OutputDir: imgDir,
	}
	imgSvc := imagegen.NewService(imgCfg, nil)

	ctrl := api.GetMedicalCrawlerController()
	ctrl.SetOutputPath(outPath)
	ctrl.SetParaphraser(&mockFastParaphraser{})
	ctrl.SetImageGenerator(imgSvc)

	req := api.CrawlRequest{
		Topic:   "diabetes",
		Source:  "all",
		Limit:   2,
		Trigger: "manual",
	}

	t.Logf("[STEP 1] Launching Manual Scraping (Limit: 2, Topic: %s)...", req.Topic)
	session, err := ctrl.StartCrawl(req)
	if err != nil {
		t.Fatalf("failed to start manual crawl: %v", err)
	}
	t.Logf("  Session ID: %s", session.ID)

	// Poll until completed
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		st := ctrl.GetStatus()
		if st.Status == "Completed" || st.Status == "Failed" {
			break
		}
	}

	finalSt := ctrl.GetStatus()
	t.Logf("[STEP 2] Session finished with status: %s | Collected: %d | Total Database Articles: %d",
		finalSt.Status, finalSt.Collected, finalSt.TotalDatabaseArticles)

	if finalSt.Status != "Completed" {
		t.Fatalf("manual crawl session expected 'Completed', got %q (Error: %s)", finalSt.Status, finalSt.ErrorMessage)
	}

	if finalSt.Collected == 0 {
		t.Fatalf("expected at least 1 collected article, got 0")
	}

	// Read and verify articles from output file
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("failed to read output file %s: %v", outPath, err)
	}

	var articles []model.DiskArticle
	if err := json.Unmarshal(data, &articles); err != nil {
		t.Fatalf("failed to parse output json: %v", err)
	}

	t.Logf("[STEP 3] Verifying %d articles in database...", len(articles))
	imageGenCount := 0

	for idx, art := range articles {
		t.Logf("  Article #%d: ID=%s | Title=%q | Image=%s", idx+1, art.ID, art.Title, art.Image)

		if !strings.HasPrefix(art.Title, "Langkah Efektif:") {
			t.Errorf("article #%d title was not paraphrased: %q", idx+1, art.Title)
		}
		if len(art.Description) == 0 {
			t.Errorf("article #%d has empty description", idx+1)
		}

		// Check generated image existence
		if strings.HasPrefix(art.Image, imgDir) || strings.HasPrefix(art.Image, "gambar/") || strings.Contains(art.Image, "gambar") {
			imageGenCount++
			fi, statErr := os.Stat(art.Image)
			if statErr != nil {
				// Check relative to tempDir
				relPath := filepath.Join(tempDir, art.Image)
				fi, statErr = os.Stat(relPath)
			}
			if statErr != nil {
				t.Errorf("article #%d generated image file missing on disk (%s): %v", idx+1, art.Image, statErr)
			} else if fi.Size() == 0 {
				t.Errorf("article #%d generated image file is 0 bytes (%s)", idx+1, art.Image)
			} else {
				t.Logf("  ✔ Image verified on disk: %s (%d bytes)", art.Image, fi.Size())
			}
		}
	}

	t.Logf("[STEP 4] Total articles with verified AI generated images: %d/%d", imageGenCount, len(articles))
	if imageGenCount == 0 {
		t.Errorf("expected at least 1 article to have a generated AI image path")
	}

	// Verify that the prompt sent to image generator was properly constructed from the paraphrased title
	if len(receivedPrompts) == 0 {
		t.Errorf("expected image generator to receive prompts")
	} else {
		for pIdx, prompt := range receivedPrompts {
			t.Logf("  Received Prompt #%d: %s", pIdx+1, prompt)
			lowerP := strings.ToLower(prompt)
			if !strings.Contains(lowerP, "faceless minimalist") && !strings.Contains(lowerP, "faceless editorial") {
				t.Errorf("prompt #%d is not a valid faceless editorial prompt: %s", pIdx+1, prompt)
			}
		}
	}
}
