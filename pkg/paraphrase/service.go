package paraphrase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"maps-scraper/pkg/model"
)

var (
	ErrTestLimitReached = errors.New("paraphrase test limit reached (no further articles will be processed)")
	ErrAlreadyProcessed = errors.New("article has already been paraphrased")
)

// ParaphraseStats tracks runtime paraphrase metrics.
type ParaphraseStats struct {
	TotalProcessed int `json:"total_processed"`
	TotalSuccess   int `json:"total_success"`
	TotalFailed    int `json:"total_failed"`
	TestLimit      int `json:"test_limit"`
	Workers        int `json:"workers"`
}

// ParaphraseService is the public interface for the paraphrase module.
type ParaphraseService interface {
	IsEnabled() bool
	GetTestLimit() int
	CanProcessMore() bool
	ParaphraseArticle(ctx context.Context, art *model.Article) (*model.Article, error)
	ParaphraseArticleWithWorker(ctx context.Context, workerID int, art *model.Article) (*model.Article, error)
	ParaphraseBatch(ctx context.Context, articles []*model.Article) ([]*model.Article, []error)
	GetStats() ParaphraseStats
	ResetProcessedCount()
}

// Service coordinates LLM paraphrase API execution with safety limits, worker pool, and deduplication.
type Service struct {
	cfg       Config
	client    *LLMClient
	mu        sync.RWMutex
	processed int
	success   int
	failed    int
	seenURLs  map[string]bool
	seenIDs   map[string]bool
	workerSem chan int
}

// NewService creates an initialized Service instance.
func NewService(cfg Config, client *LLMClient) *Service {
	if client == nil {
		client = NewLLMClient(cfg, nil)
	}

	numWorkers := cfg.Workers
	if numWorkers <= 0 || numWorkers > 1 {
		numWorkers = 1
	}

	sem := make(chan int, numWorkers)
	for i := 1; i <= numWorkers; i++ {
		sem <- i
	}

	return &Service{
		cfg:       cfg,
		client:    client,
		seenURLs:  make(map[string]bool),
		seenIDs:   make(map[string]bool),
		workerSem: sem,
	}
}

// IsEnabled reports whether paraphrasing is enabled in config and API key is provided.
func (s *Service) IsEnabled() bool {
	return s.cfg.Enabled && strings.TrimSpace(s.cfg.APIKey) != ""
}

// GetTestLimit returns the maximum allowed test articles.
func (s *Service) GetTestLimit() int {
	return s.cfg.TestLimit
}

// CanProcessMore reports whether the test limit has not yet been exceeded.
func (s *Service) CanProcessMore() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg.TestLimit <= 0 {
		return true
	}
	return s.processed < s.cfg.TestLimit
}

// ResetProcessedCount resets test counters and duplicate tracking caches.
func (s *Service) ResetProcessedCount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.processed = 0
	s.success = 0
	s.failed = 0
	s.seenURLs = make(map[string]bool)
	s.seenIDs = make(map[string]bool)
}

// GetStats returns a snapshot of paraphrase execution metrics.
func (s *Service) GetStats() ParaphraseStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	numWorkers := s.cfg.Workers
	if numWorkers <= 0 {
		numWorkers = DefaultWorkers
	}
	return ParaphraseStats{
		TotalProcessed: s.processed,
		TotalSuccess:   s.success,
		TotalFailed:    s.failed,
		TestLimit:      s.cfg.TestLimit,
		Workers:        numWorkers,
	}
}

// ParaphraseArticle executes LLM paraphrasing for a single article using worker pool concurrency.
func (s *Service) ParaphraseArticle(ctx context.Context, art *model.Article) (*model.Article, error) {
	if art == nil {
		return nil, errors.New("nil article provided to paraphrase")
	}

	if !s.IsEnabled() {
		return art, nil
	}

	// Acquire a worker ID from pool
	var workerID int
	select {
	case workerID = <-s.workerSem:
		defer func() { s.workerSem <- workerID }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	return s.ParaphraseArticleWithWorker(ctx, workerID, art)
}

// ParaphraseArticleWithWorker executes LLM paraphrasing for a single article with explicit worker ID tagging.
func (s *Service) ParaphraseArticleWithWorker(ctx context.Context, workerID int, art *model.Article) (*model.Article, error) {
	if art == nil {
		return nil, errors.New("nil article provided to paraphrase")
	}

	if !s.IsEnabled() {
		return art, nil
	}

	if workerID <= 0 {
		workerID = 1
	}

	// 1. Check duplicate API call prevention
	urlKey := strings.ToLower(strings.TrimSpace(art.SourceURL))
	idKey := strings.TrimSpace(art.ID)

	s.mu.RLock()
	if (urlKey != "" && s.seenURLs[urlKey]) || (idKey != "" && s.seenIDs[idKey]) {
		s.mu.RUnlock()
		log.Printf("[PARAPHRASE][Worker-%d] Article already processed (ID: %s | URL: %s) -> SKIP\n", workerID, idKey, urlKey)
		return nil, ErrAlreadyProcessed
	}

	// 2. Check test limit
	if s.cfg.TestLimit > 0 && s.processed >= s.cfg.TestLimit {
		s.mu.RUnlock()
		log.Printf("[PARAPHRASE][Worker-%d] Limit reached (%d/%d) -> SKIP article: %q\n", workerID, s.processed, s.cfg.TestLimit, art.Title)
		return nil, ErrTestLimitReached
	}
	s.mu.RUnlock()

	s.mu.Lock()
	// Double-check test limit under write lock
	if s.cfg.TestLimit > 0 && s.processed >= s.cfg.TestLimit {
		s.mu.Unlock()
		log.Printf("[PARAPHRASE][Worker-%d] Limit reached (%d/%d) -> SKIP article: %q\n", workerID, s.processed, s.cfg.TestLimit, art.Title)
		return nil, ErrTestLimitReached
	}
	s.processed++
	s.mu.Unlock()

	log.Printf("[PARAPHRASE][Worker-%d] Processing article: %s\n", workerID, art.Title)

	// 3. Call LLM API with automatic retry
	result, err := s.client.CallParaphraseWithWorker(ctx, workerID, art.Title, art.Description)
	if err != nil {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		return nil, fmt.Errorf("paraphrase API call failed for %q: %w", art.Title, err)
	}

	// 4. Validate output
	if strings.TrimSpace(result.Title) == "" {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		log.Printf("[PARAPHRASE][Worker-%d] Error: Paraphrased title is empty\n", workerID)
		return nil, ErrEmptyTitle
	}

	if len(result.Description) == 0 {
		s.mu.Lock()
		s.failed++
		s.mu.Unlock()
		log.Printf("[PARAPHRASE][Worker-%d] Error: Paraphrased content is empty\n", workerID)
		return nil, ErrEmptyContent
	}

	s.mu.Lock()
	s.success++
	if urlKey != "" {
		s.seenURLs[urlKey] = true
	}
	if idKey != "" {
		s.seenIDs[idKey] = true
	}
	s.mu.Unlock()

	// 5. Construct and return final article preserving ALL metadata
	paraphrasedArt := &model.Article{
		ID:           art.ID,
		Title:        result.Title,
		Image:        art.Image,
		Category:     art.Category,
		Description:  result.Description,
		SourceURL:    art.SourceURL,
		ScrapedAt:    art.ScrapedAt,
		CrawlSession: art.CrawlSession,
		RunID:        art.RunID,
	}

	return paraphrasedArt, nil
}

// ParaphraseBatch processes a batch of articles concurrently using the configured worker pool.
func (s *Service) ParaphraseBatch(ctx context.Context, articles []*model.Article) ([]*model.Article, []error) {
	if len(articles) == 0 {
		return nil, nil
	}

	results := make([]*model.Article, len(articles))
	errs := make([]error, len(articles))

	numWorkers := s.cfg.Workers
	if numWorkers <= 0 {
		numWorkers = DefaultWorkers
	}

	type jobItem struct {
		index int
		art   *model.Article
	}

	jobs := make(chan jobItem, len(articles))
	for i, a := range articles {
		jobs <- jobItem{index: i, art: a}
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 1; w <= numWorkers; w++ {
		workerID := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				res, err := s.ParaphraseArticleWithWorker(ctx, workerID, job.art)
				results[job.index] = res
				errs[job.index] = err
			}
		}()
	}

	wg.Wait()
	return results, errs
}

// GetClient returns the underlying LLMClient instance.
func (s *Service) GetClient() *LLMClient {
	return s.client
}

