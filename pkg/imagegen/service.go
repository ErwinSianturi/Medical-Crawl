package imagegen

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"maps-scraper/pkg/model"
)

var (
	ErrNilArticle         = errors.New("nil article provided to image generator")
	ErrDisabled           = errors.New("image generation is disabled")
	ErrAlreadyGenerated   = errors.New("article already has a generated image")
	ErrTestLimitExceeded  = errors.New("image generation test limit reached")
)

// ImageGenStats captures execution metrics for the image generation stage.
type ImageGenStats struct {
	TotalProcessed int `json:"total_processed"`
	TotalSuccess   int `json:"total_success"`
	TotalFailed    int `json:"total_failed"`
	TotalSkipped   int `json:"total_skipped"`
	Workers        int `json:"workers"`
}

// ImageGenerator defines the public interface for the AI Image Generation stage.
type ImageGenerator interface {
	IsEnabled() bool
	GetStats() ImageGenStats
	ResetStats()
	ProcessArticle(ctx context.Context, art *model.Article) *model.Article
	ProcessArticleWithWorker(ctx context.Context, workerID int, art *model.Article) (*model.Article, error)
	GenerateForArticle(ctx context.Context, workerID int, art *model.Article, forceRegenerate bool) (string, error)
}

// Service coordinates prompt building, API communication, image validation,
// and safe storage/replacement with concurrency management.
type Service struct {
	cfg       Config
	client    *Client
	mu        sync.RWMutex
	processed int
	success   int
	failed        int
	skipped       int
	workerSem     chan int
	promptBuilder *AdaptivePromptBuilder
}

// NewService creates an initialized ImageGenerator service.
func NewService(cfg Config, client *Client) *Service {
	if client == nil {
		client = NewClient(cfg, nil)
	}

	pb := NewAdaptivePromptBuilder(cfg.LLMAPIKey, cfg.LLMAPIURL, cfg.LLMModel)

	numWorkers := cfg.Workers
	if numWorkers <= 0 {
		numWorkers = DefaultWorkers
	}

	sem := make(chan int, numWorkers)
	for i := 1; i <= numWorkers; i++ {
		sem <- i
	}

	return &Service{
		cfg:           cfg,
		client:        client,
		workerSem:     sem,
		promptBuilder: pb,
	}
}

// IsEnabled reports whether the image generator is actively configured and enabled.
func (s *Service) IsEnabled() bool {
	return s.cfg.Enabled && strings.TrimSpace(s.cfg.APIURL) != "" && strings.TrimSpace(s.cfg.APIKey) != ""
}

// GetStats returns a point-in-time snapshot of telemetry.
func (s *Service) GetStats() ImageGenStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return ImageGenStats{
		TotalProcessed: s.processed,
		TotalSuccess:   s.success,
		TotalFailed:    s.failed,
		TotalSkipped:   s.skipped,
		Workers:        s.cfg.Workers,
	}
}

// ResetStats clears execution metrics.
func (s *Service) ResetStats() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.processed = 0
	s.success = 0
	s.failed = 0
	s.skipped = 0
}

// ProcessArticle runs Stage 2 for an article safely.
// If generation succeeds, it returns the article pointing to the generated image.
// If generation fails or is disabled, it returns the article with its original image preserved.
func (s *Service) ProcessArticle(ctx context.Context, art *model.Article) *model.Article {
	if art == nil {
		return nil
	}

	if !s.IsEnabled() {
		log.Printf("[IMAGE] Generation paused/disabled: preserving original scraped image (%s)", art.Image)
		return art
	}

	// Acquire worker from pool
	var workerID int
	select {
	case workerID = <-s.workerSem:
		defer func() { s.workerSem <- workerID }()
	case <-ctx.Done():
		log.Printf("[IMAGE] Generation failed: context cancelled (%v)", ctx.Err())
		log.Printf("[IMAGE] Using fallback image: %s", art.Image)
		return art
	}

	updatedArt, err := s.ProcessArticleWithWorker(ctx, workerID, art)
	if err != nil {
		// Log failure and preserve original article uncorrupted
		log.Printf("[IMAGE] Generation failed: %v", err)
		log.Printf("[IMAGE] Using fallback image: %s", art.Image)
		return art
	}

	return updatedArt
}

// ProcessArticleWithWorker runs Stage 2 tagged with the specific worker ID.
func (s *Service) ProcessArticleWithWorker(ctx context.Context, workerID int, art *model.Article) (*model.Article, error) {
	if art == nil {
		return nil, ErrNilArticle
	}

	if !s.IsEnabled() {
		return art, nil
	}

	newImagePath, err := s.GenerateForArticle(ctx, workerID, art, false)
	if err != nil {
		if errors.Is(err, ErrAlreadyGenerated) {
			return art, nil
		}
		return art, err
	}

	// Clone article with updated image field
	updated := *art
	updated.Image = newImagePath
	return &updated, nil
}

// GenerateForArticle executes the generation pipeline:
// Paraphrased Title -> Build Prompt -> Call API -> Validate Image -> Save to Disk -> Return Local Path.
func (s *Service) GenerateForArticle(ctx context.Context, workerID int, art *model.Article, forceRegenerate bool) (string, error) {
	if art == nil {
		return "", ErrNilArticle
	}

	if !s.IsEnabled() {
		return "", ErrDisabled
	}

	outputDir := s.cfg.OutputDir
	if outputDir == "" {
		outputDir = DefaultOutputDir
	}

	// 1. Idempotency Check
	// If the article already points to a local image that exists on disk, skip regeneration unless forced
	cleanExistingImage := strings.TrimSpace(art.Image)
	slashOutputDir := filepath.ToSlash(filepath.Clean(outputDir))
	slashExistingImage := filepath.ToSlash(cleanExistingImage)

	if !forceRegenerate && (strings.HasPrefix(slashExistingImage, "gambar/") || strings.HasPrefix(slashExistingImage, slashOutputDir+"/")) {
		if fi, err := os.Stat(cleanExistingImage); err == nil && fi.Size() > 0 {
			s.mu.Lock()
			s.skipped++
			s.mu.Unlock()
			log.Printf("[IMAGE][Worker-%d] Article already has verified generated image (%s) -> SKIP", workerID, cleanExistingImage)
			return cleanExistingImage, ErrAlreadyGenerated
		}
	}

	// 2. Test Limit Check
	s.mu.RLock()
	if s.cfg.TestLimit > 0 && s.processed >= s.cfg.TestLimit {
		s.mu.RUnlock()
		log.Printf("[IMAGE][Worker-%d] Test limit reached (%d/%d) -> SKIP image generation for %q", workerID, s.processed, s.cfg.TestLimit, art.Title)
		return "", ErrTestLimitExceeded
	}
	s.mu.RUnlock()

	s.mu.Lock()
	if s.cfg.TestLimit > 0 && s.processed >= s.cfg.TestLimit {
		s.mu.Unlock()
		log.Printf("[IMAGE][Worker-%d] Test limit reached (%d/%d) -> SKIP image generation for %q", workerID, s.processed, s.cfg.TestLimit, art.Title)
		return "", ErrTestLimitExceeded
	}
	s.processed++
	s.mu.Unlock()

	log.Printf("[IMAGE][Worker-%d] Starting generation", workerID)
	log.Printf("[IMAGE][Worker-%d] Article ID: %s", workerID, art.ID)
	log.Printf("[IMAGE][Worker-%d] Paraphrased Title: %s", workerID, art.Title)

	// 3. Build Prompt from Paraphrased Title and Category
	log.Printf("[IMAGE][Worker-%d] Building adaptive prompt", workerID)
	prompt, pErr := s.promptBuilder.BuildAdaptivePrompt(ctx, art.Title, art.Category)
	if pErr != nil {
		log.Printf("[IMAGE][Worker-%d] Warning: Adaptive prompt failed: %v", workerID, pErr)
	}
	log.Printf("[IMAGE][Worker-%d] Generated Prompt: %s", workerID, prompt)

	// 4. Send API Request with Timeout
	timeout := s.cfg.Timeout
	if timeout <= 0 {
		timeout = time.Duration(DefaultTimeoutSeconds) * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	log.Printf("[IMAGE][Worker-%d] Sending generation request...", workerID)
	imageBytes, err := s.client.GenerateImageWithWorker(reqCtx, workerID, prompt)
	if err != nil {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		return "", fmt.Errorf("image generation request failed: %w", err)
	}
	log.Printf("[IMAGE][Worker-%d] Generation successful (%d bytes received)", workerID, len(imageBytes))

	// 5. Validate Image Bytes (decode header & dimensions)
	log.Printf("[IMAGE][Worker-%d] Validating image", workerID)
	format, width, height, err := ValidateImageBytes(imageBytes)
	if err != nil {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		return "", fmt.Errorf("image validation failed: %w", err)
	}
	log.Printf("[IMAGE][Worker-%d] Image validation passed (format: %s, dimensions: %dx%d)", workerID, format, width, height)

	// 6. Save Validated Image Locally with Sanitized Filename
	filename := SanitizeFilename(art.Title, art.ID)
	log.Printf("[IMAGE][Worker-%d] Saving generated image as %s", workerID, filename)
	savedPath, err := SaveImage(imageBytes, filename, outputDir)
	if err != nil {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		return "", fmt.Errorf("saving image to disk failed: %w", err)
	}

	// 7. Success: Safe Image Replacement
	log.Printf("[IMAGE][Worker-%d] Replacing old image (was: %s) -> new: %s", workerID, art.Image, savedPath)

	// Clean up old local image file if previously generated to prevent disk leak
	if cleanExistingImage != savedPath {
		RemovePreviousLocalImage(cleanExistingImage, outputDir)
	}

	s.mu.Lock()
	s.success++
	s.mu.Unlock()

	log.Printf("[IMAGE][Worker-%d] Image generation completed successfully", workerID)
	return savedPath, nil
}
