package imagegen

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

	"maps-scraper/pkg/model"
)

// helper to create a valid minimal 100x100 JPEG image in memory
func createTestJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	// Draw a blue medical background
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, color.RGBA{R: 50, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("failed to encode test jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestBuildImagePrompt(t *testing.T) {
	tests := []struct {
		name          string
		title         string
		category      string
		expectedWords []string
	}{
		{
			name:     "Volcanic ash health effects",
			title:    "Dampak Abu Vulkanik bagi Kesehatan dan Cara Mencegah Paparannya",
			category: "Kesehatan Lingkungan",
			expectedWords: []string{
				"2d flat vector",
				"respirator mask",
				"pure white background",
				"no text",
				"no watermark",
			},
		},
		{
			name:     "Numbered prefix stripped",
			title:    "13 Langkah Melindungi Anak dari Paparan Abu Vulkanik Sesuai Rekomendasi IDAI",
			category: "Kesehatan Anak",
			expectedWords: []string{
				"2d flat vector",
				"face mask",
				"no watermark",
				"no logo",
			},
		},
		{
			name:     "Skin mole medical check",
			title:    "5 Cara Efektif Menghilangkan Tahi Lalat yang Aman Dilakukan",
			category: "Perawatan Kulit",
			expectedWords: []string{
				"2d flat vector",
				"magnifying glass",
				"pure white background",
			},
		},
		{
			name:     "Dental hygiene",
			title:    "6 Tanda Bahaya Sikat Gigi Perlu Segera Diganti",
			category: "Gigi Dan Mulut",
			expectedWords: []string{
				"2d flat vector",
				"toothbrush",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prompt := BuildImagePrompt(tt.title, tt.category)
			for _, exp := range tt.expectedWords {
				if !strings.Contains(strings.ToLower(prompt), strings.ToLower(exp)) {
					t.Errorf("expected prompt to contain %q, got: %s", exp, prompt)
				}
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name      string
		title     string
		articleID string
		validate  func(t *testing.T, filename string)
	}{
		{
			name:      "Normal medical title",
			title:     "Dampak Abu Vulkanik bagi Kesehatan",
			articleID: "art_fe21abbe478f",
			validate: func(t *testing.T, fn string) {
				if !strings.HasPrefix(fn, "dampak-abu-vulkanik-bagi-kesehatan-") {
					t.Errorf("unexpected prefix: %s", fn)
				}
				if !strings.HasSuffix(fn, ".jpg") {
					t.Errorf("expected .jpg suffix, got: %s", fn)
				}
				if !strings.Contains(fn, "fe21abbe") {
					t.Errorf("expected hash suffix in filename, got: %s", fn)
				}
			},
		},
		{
			name:      "Illegal filesystem characters",
			title:     "Bolehkah Gula Garam: 100% Bebas? <Bukan!> & \"Aman\" | / \\",
			articleID: "art_12345678abcd",
			validate: func(t *testing.T, fn string) {
				if strings.ContainsAny(fn, `\/:*?"<>|%&`) {
					t.Errorf("filename contains illegal characters: %s", fn)
				}
				if strings.Contains(fn, "--") {
					t.Errorf("filename contains consecutive dashes: %s", fn)
				}
			},
		},
		{
			name:      "Very long title truncation",
			title:     "Ini Adalah Judul Artikel Yang Sangat Panjang Sekali Melebihi Batas Karakter Normal Sistem Berkas Sehingga Harus Dipotong Secara Aman Tanpa Merusak Sistem Operasi",
			articleID: "art_longlong1234",
			validate: func(t *testing.T, fn string) {
				if len(fn) > 80 {
					t.Errorf("filename is too long: %d chars (%s)", len(fn), fn)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn := SanitizeFilename(tt.title, tt.articleID)
			tt.validate(t, fn)
		})
	}
}

func TestValidateImageBytes(t *testing.T) {
	validJPEG := createTestJPEG(t)

	t.Run("Valid JPEG", func(t *testing.T) {
		format, w, h, err := ValidateImageBytes(validJPEG)
		if err != nil {
			t.Fatalf("expected valid image, got err: %v", err)
		}
		if format != "jpeg" {
			t.Errorf("expected format jpeg, got %s", format)
		}
		if w != 100 || h != 100 {
			t.Errorf("expected 100x100, got %dx%d", w, h)
		}
	})

	t.Run("Empty bytes", func(t *testing.T) {
		_, _, _, err := ValidateImageBytes([]byte{})
		if err == nil {
			t.Error("expected error for empty bytes")
		}
	})

	t.Run("Truncated bytes", func(t *testing.T) {
		_, _, _, err := ValidateImageBytes(validJPEG[:20])
		if err == nil {
			t.Error("expected error for truncated bytes")
		}
	})

	t.Run("Plain text pretending to be image", func(t *testing.T) {
		_, _, _, err := ValidateImageBytes([]byte("<!DOCTYPE html><html><body>Error 500</body></html>"))
		if err == nil {
			t.Error("expected error for html text")
		}
	})
}

func TestService_ProcessArticle_EndToEnd(t *testing.T) {
	validJPEG := createTestJPEG(t)
	tmpDir, err := os.MkdirTemp("", "imagegen_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Mock Server
	var requestCount int
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++

		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-secret-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var payload RequestPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Prompt == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Prompt is required"})
			return
		}

		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(validJPEG)
	}))
	defer mockServer.Close()

	cfg := Config{
		Enabled:    true,
		APIKey:     "test-secret-key",
		APIURL:     mockServer.URL,
		Timeout:    5 * time.Second,
		Workers:    1,
		MaxRetries: 2,
		OutputDir:  tmpDir,
	}

	svc := NewService(cfg, nil)
	if !svc.IsEnabled() {
		t.Fatal("expected service to be enabled")
	}

	origImage := "https://example.com/original-scraped-photo.jpg"
	art := &model.Article{
		ID:          "art_test001",
		Title:       "Dampak Abu Vulkanik bagi Kesehatan Anak",
		Category:    "Kesehatan Anak",
		Image:       origImage,
		Description: model.ArticleDescription{"Deskripsi abu vulkanik."},
		SourceURL:   "https://health.detik.com/berita/d-12345",
	}

	ctx := context.Background()
	result := svc.ProcessArticle(ctx, art)

	if result == nil {
		t.Fatal("expected non-nil processed article")
	}

	// Verify image field replaced
	if result.Image == origImage {
		t.Errorf("image was not replaced; still points to %s", origImage)
	}

	if !strings.HasPrefix(result.Image, filepath.ToSlash(tmpDir)) && !strings.HasSuffix(result.Image, ".jpg") {
		t.Errorf("unexpected image path: %s", result.Image)
	}

	// Verify image file actually exists on disk and is non-empty
	fi, err := os.Stat(result.Image)
	if err != nil {
		t.Fatalf("saved image does not exist on disk at %s: %v", result.Image, err)
	}
	if fi.Size() != int64(len(validJPEG)) {
		t.Errorf("expected size %d, got %d", len(validJPEG), fi.Size())
	}

	// Verify telemetry stats
	stats := svc.GetStats()
	if stats.TotalSuccess != 1 || stats.TotalProcessed != 1 {
		t.Errorf("unexpected stats: %+v", stats)
	}

	// Test Idempotency: re-running on the same article should skip API call
	requestCountBefore := requestCount
	reResult := svc.ProcessArticle(ctx, result)
	if reResult.Image != result.Image {
		t.Errorf("expected idempotent image path %s, got %s", result.Image, reResult.Image)
	}
	if requestCount != requestCountBefore {
		t.Errorf("expected no additional API call for idempotent article, got %d calls", requestCount-requestCountBefore)
	}
}

func TestService_ProcessArticle_FailurePreservesOriginal(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "imagegen_fail_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Mock server that returns 500 error
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Cloudflare Workers AI unavailable"})
	}))
	defer mockServer.Close()

	cfg := Config{
		Enabled:    true,
		APIKey:     "wrong-key",
		APIURL:     mockServer.URL,
		Timeout:    2 * time.Second,
		Workers:    1,
		MaxRetries: 1,
		OutputDir:  tmpDir,
	}

	svc := NewService(cfg, nil)

	origImage := "https://example.com/keep-original-image.jpg"
	art := &model.Article{
		ID:          "art_fail001",
		Title:       "Uji Coba Kegagalan Server Gambar",
		Category:    "Umum",
		Image:       origImage,
		Description: model.ArticleDescription{"Deskripsi artikel yang aman."},
	}

	ctx := context.Background()
	result := svc.ProcessArticle(ctx, art)

	if result == nil {
		t.Fatal("expected article to not be destroyed")
	}

	// CRITICAL SAFETY REQUIREMENT:
	// Original image must be preserved, article must remain valid, never corrupt article!
	if result.Image != origImage {
		t.Errorf("CRITICAL: expected original image %q to be preserved, got %q", origImage, result.Image)
	}

	stats := svc.GetStats()
	if stats.TotalFailed != 1 {
		t.Errorf("expected TotalFailed = 1, got %+v", stats)
	}
}

func TestService_ProcessArticle_DisabledPassThrough(t *testing.T) {
	cfg := Config{
		Enabled: false, // disabled
	}

	svc := NewService(cfg, nil)
	if svc.IsEnabled() {
		t.Error("expected service to report disabled")
	}

	origImage := "https://example.com/orig.jpg"
	art := &model.Article{
		ID:    "art_disabled",
		Title: "Judul Artikel Biasa",
		Image: origImage,
	}

	result := svc.ProcessArticle(context.Background(), art)
	if result.Image != origImage {
		t.Errorf("expected image to be untouched when disabled")
	}
}

func TestService_ProcessArticle_UnauthorizedError(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
	}))
	defer mockServer.Close()

	cfg := Config{
		Enabled:    true,
		APIKey:     "invalid-key",
		APIURL:     mockServer.URL,
		Timeout:    2 * time.Second,
		Workers:    1,
		MaxRetries: 1,
		OutputDir:  t.TempDir(),
	}

	svc := NewService(cfg, nil)
	origImage := "https://example.com/orig-scraped.jpg"
	art := &model.Article{
		ID:    "art_unauth",
		Title: "Test Unauthorized Handling",
		Image: origImage,
	}

	result := svc.ProcessArticle(context.Background(), art)
	if result.Image != origImage {
		t.Errorf("expected original image to be preserved on 401, got %s", result.Image)
	}
	if svc.GetStats().TotalFailed != 1 {
		t.Errorf("expected 1 failed, got %+v", svc.GetStats())
	}
}

func TestService_ProcessArticle_CorruptedImageResponse(t *testing.T) {
	// Server returns HTTP 200 OK but body is corrupt HTML instead of JPEG
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>Corrupted payload pretending to be image</html>"))
	}))
	defer mockServer.Close()

	cfg := Config{
		Enabled:    true,
		APIKey:     "key",
		APIURL:     mockServer.URL,
		Timeout:    2 * time.Second,
		Workers:    1,
		MaxRetries: 1,
		OutputDir:  t.TempDir(),
	}

	svc := NewService(cfg, nil)
	origImage := "https://example.com/original-untouched.jpg"
	art := &model.Article{
		ID:    "art_corrupt",
		Title: "Test Corrupt Payload Validation",
		Image: origImage,
	}

	result := svc.ProcessArticle(context.Background(), art)
	if result.Image != origImage {
		t.Errorf("CRITICAL: expected original image preserved on corrupt bytes, got %s", result.Image)
	}
	if svc.GetStats().TotalFailed != 1 {
		t.Errorf("expected 1 failed on corrupt bytes, got %+v", svc.GetStats())
	}
}

