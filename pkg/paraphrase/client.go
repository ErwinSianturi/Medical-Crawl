package paraphrase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	Default503CooldownThreshold = 5
	Default503CooldownDuration  = 2 * time.Minute // Jeda pendinginan 1 - 3 menit (default 2 menit / 120s)
	Default503MaxRetries        = 15
)

var (
	ErrMissingAPIKey   = errors.New("paraphrase API key is missing (check LLM_API_KEY in .env)")
	ErrEmptyResponse   = errors.New("paraphrase API returned empty response")
	ErrEmptyTitle      = errors.New("paraphrase result has empty title")
	ErrEmptyContent    = errors.New("paraphrase result has empty content")
	ErrInvalidResponse = errors.New("failed to parse JSON response from LLM")
	ErrRateLimit       = errors.New("paraphrase API rate limit exceeded (HTTP 429)")
	ErrAuthentication  = errors.New("paraphrase API authentication failed (HTTP 401/403: check your API key)")
	ErrAPIServer       = errors.New("paraphrase API server returned an error (HTTP 5xx)")
)

// LLMClient sends requests to an LLM provider.
type LLMClient struct {
	cfg        Config
	httpClient *http.Client

	mu503               sync.Mutex
	consecutive503Count int
	cooldownThreshold   int
	cooldownDuration    time.Duration
}

// NewLLMClient creates a new LLMClient.
func NewLLMClient(cfg Config, client *http.Client) *LLMClient {
	if client == nil {
		client = &http.Client{
			Timeout: cfg.Timeout,
		}
	}
	return &LLMClient{
		cfg:               cfg,
		httpClient:        client,
		cooldownThreshold: Default503CooldownThreshold,
		cooldownDuration:  Default503CooldownDuration,
	}
}

// ChatMessage represents a chat completion message.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatCompletionRequest is the standard OpenAI-compatible payload.
type ChatCompletionRequest struct {
	Model          string                 `json:"model"`
	Messages       []ChatMessage          `json:"messages"`
	Temperature    float64                `json:"temperature"`
	ResponseFormat map[string]interface{} `json:"response_format,omitempty"`
}

// ChatCompletionResponse is the standard OpenAI-compatible response.
type ChatCompletionResponse struct {
	ID      string `json:"id"`
	Choices []struct {
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

// GeminiPart represents a text part in Gemini request/response.
type GeminiPart struct {
	Text string `json:"text"`
}

// GeminiContent represents content in Gemini request/response.
type GeminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []GeminiPart `json:"parts"`
}

// GeminiGenerateRequest is the payload for Google Gemini generateContent REST API.
type GeminiGenerateRequest struct {
	SystemInstruction *GeminiContent  `json:"system_instruction,omitempty"`
	Contents          []GeminiContent `json:"contents"`
	GenerationConfig  struct {
		Temperature      float64 `json:"temperature"`
		ResponseMimeType string  `json:"responseMimeType,omitempty"`
	} `json:"generationConfig"`
}

// GeminiGenerateResponse is the response from Google Gemini generateContent REST API.
type GeminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []GeminiPart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// ParaphraseResult holds the parsed and validated title and paragraphs.
type ParaphraseResult struct {
	Title       string   `json:"title"`
	Description []string `json:"description"`
}

// rawParaphraseOutput is used for intermediate unmarshaling.
type rawParaphraseOutput struct {
	Title      string          `json:"title"`
	Content    json.RawMessage `json:"content"`
	Paragraphs []string        `json:"paragraphs,omitempty"`
}

// isGemini returns true if configuring Google Gemini native REST API.
func (c *LLMClient) isGemini() bool {
	if strings.Contains(c.cfg.BaseURL, "generativelanguage.googleapis.com") {
		return !strings.Contains(c.cfg.BaseURL, "/openai")
	}
	if strings.Contains(c.cfg.BaseURL, "/v1") || strings.Contains(c.cfg.BaseURL, "/openai") {
		return false
	}
	return strings.HasPrefix(strings.ToLower(c.cfg.Model), "gemini")
}

// getBackoffDelay calculates exponential backoff delay based on attempt count.
// Attempt 1 -> 2s, Attempt 2 -> 5s, Attempt 3 -> 10s
func getBackoffDelay(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 2 * time.Second
	case 2:
		return 5 * time.Second
	default:
		return 10 * time.Second
	}
}

// SetCooldownDuration allows adjusting cooldown duration (useful for tests or custom settings).
func (c *LLMClient) SetCooldownDuration(d time.Duration) {
	c.mu503.Lock()
	defer c.mu503.Unlock()
	c.cooldownDuration = d
}

// SetCooldownThreshold allows adjusting threshold count before triggering cooldown (default 5).
func (c *LLMClient) SetCooldownThreshold(n int) {
	c.mu503.Lock()
	defer c.mu503.Unlock()
	c.cooldownThreshold = n
}

// GetConsecutive503Count returns current consecutive 503 count.
func (c *LLMClient) GetConsecutive503Count() int {
	c.mu503.Lock()
	defer c.mu503.Unlock()
	return c.consecutive503Count
}

// reset503Count resets the consecutive 503 error counter to 0 upon successful API response.
func (c *LLMClient) reset503Count() {
	c.mu503.Lock()
	c.consecutive503Count = 0
	c.mu503.Unlock()
}

// is503Error detects whether an HTTP status code, response body, or error represents a 503 Service Unavailable or server overload.
func is503Error(statusCode int, body string, err error) bool {
	if statusCode == http.StatusServiceUnavailable {
		return true
	}

	if err != nil {
		errLower := strings.ToLower(err.Error())
		if strings.Contains(errLower, "503") ||
			strings.Contains(errLower, "service unavailable") ||
			strings.Contains(errLower, "model is overloaded") ||
			strings.Contains(errLower, "server is overloaded") ||
			strings.Contains(errLower, "server is busy") ||
			strings.Contains(errLower, "temporarily unavailable") ||
			strings.Contains(errLower, "resource has been exhausted") ||
			strings.Contains(errLower, "unavailable") {
			return true
		}
	}

	if body != "" {
		bodyLower := strings.ToLower(body)
		if strings.Contains(bodyLower, "503") ||
			strings.Contains(bodyLower, "service unavailable") ||
			strings.Contains(bodyLower, "model is overloaded") ||
			strings.Contains(bodyLower, "server is overloaded") ||
			strings.Contains(bodyLower, "server is busy") ||
			strings.Contains(bodyLower, "temporarily unavailable") ||
			strings.Contains(bodyLower, "resource has been exhausted") ||
			strings.Contains(bodyLower, "unavailable") {
			return true
		}
	}

	return false
}

// handle503Backoff records a 503 error, increments the consecutive counter,
// and if it reaches threshold (5), pauses for cooldown (1-3 min, default 2 min) before retrying.
func (c *LLMClient) handle503Backoff(ctx context.Context, workerID int, attempt int) error {
	c.mu503.Lock()
	c.consecutive503Count++
	count := c.consecutive503Count
	threshold := c.cooldownThreshold
	if threshold <= 0 {
		threshold = Default503CooldownThreshold
	}
	cooldown := c.cooldownDuration
	if cooldown <= 0 {
		cooldown = Default503CooldownDuration
	}
	c.mu503.Unlock()

	log.Printf("[PARAPHRASE][Worker-%d] ⚠️ Terdeteksi error/pesan 503 (Server Overloaded / Service Unavailable) [%d/%d]\n", workerID, count, threshold)

	if count >= threshold {
		log.Printf("[PARAPHRASE][Worker-%d] 🛑 Server parafrase mengirimkan error 503 sebanyak %d kali! Menunggu jeda pendinginan selama %v sebelum mencoba kembali agar server tidak terbebani...\n", workerID, count, cooldown)

		c.mu503.Lock()
		c.consecutive503Count = 0
		c.mu503.Unlock()

		select {
		case <-time.After(cooldown):
			log.Printf("[PARAPHRASE][Worker-%d] 🔄 Selesai jeda pendinginan %v. Melanjutkan mencoba kembali request parafrase...\n", workerID, cooldown)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	delay := getBackoffDelay(attempt)
	log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
	select {
	case <-time.After(delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// CallParaphrase calls the LLM API to paraphrase the given title and description using default Worker 1 ID.
func (c *LLMClient) CallParaphrase(ctx context.Context, title string, description []string) (*ParaphraseResult, error) {
	return c.CallParaphraseWithWorker(ctx, 1, title, description)
}

// CallParaphraseWithWorker calls the LLM API with explicit worker ID tagging for logging.
func (c *LLMClient) CallParaphraseWithWorker(ctx context.Context, workerID int, title string, description []string) (*ParaphraseResult, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return nil, ErrMissingAPIKey
	}

	userMsg := BuildUserPrompt(title, description)

	if c.isGemini() {
		return c.callGeminiAPI(ctx, workerID, userMsg)
	}

	return c.callOpenAICompatible(ctx, workerID, userMsg)
}

func (c *LLMClient) callGeminiAPI(ctx context.Context, workerID int, userMsg string) (*ParaphraseResult, error) {
	modelName := c.cfg.Model
	if modelName == "" {
		modelName = "gemini-1.5-flash"
	}
	modelName = strings.TrimPrefix(modelName, "models/")

	baseURL := strings.TrimRight(c.cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta"
	} else {
		baseURL = strings.TrimSuffix(baseURL, "/openai")
		baseURL = strings.TrimSuffix(baseURL, "/chat/completions")
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent", baseURL, modelName)

	reqPayload := GeminiGenerateRequest{
		SystemInstruction: &GeminiContent{
			Parts: []GeminiPart{{Text: SystemPrompt}},
		},
		Contents: []GeminiContent{
			{
				Role:  "user",
				Parts: []GeminiPart{{Text: userMsg}},
			},
		},
	}
	reqPayload.GenerationConfig.Temperature = 0.3
	reqPayload.GenerationConfig.ResponseMimeType = "application/json"

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal Gemini request: %w", err)
	}

	maxRetries := c.cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = DefaultMaxRetries
	}
	max503Retries := Default503MaxRetries
	if max503Retries < maxRetries {
		max503Retries = maxRetries
	}

	timeout := c.cfg.Timeout

	var lastErr error
	var finalAttempt int
	for attempt := 1; attempt <= max503Retries; attempt++ {
		finalAttempt = attempt
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}

		log.Printf("[PARAPHRASE][Worker-%d] API request attempt %d\n", workerID, attempt)

		baseCtx := context.WithoutCancel(ctx)
		var reqCtx context.Context
		var reqCancel context.CancelFunc
		if timeout > 0 {
			reqCtx, reqCancel = context.WithTimeout(baseCtx, timeout)
		} else {
			reqCtx, reqCancel = baseCtx, func() {}
		}
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if reqErr != nil {
			reqCancel()
			return nil, fmt.Errorf("failed to create HTTP request: %w", reqErr)
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", c.cfg.APIKey)

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			reqCancel()
			if timeout > 0 && errors.Is(reqCtx.Err(), context.DeadlineExceeded) && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				lastErr = fmt.Errorf("paraphrase API request timed out after %v", timeout)
				log.Printf("[PARAPHRASE][Worker-%d] Timeout after %ds\n", workerID, int(timeout.Seconds()))
			} else if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			} else {
				lastErr = fmt.Errorf("paraphrase API network error: %w", doErr)
				log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): %v\n", workerID, attempt, doErr)
			}

			is503 := is503Error(0, "", doErr)
			if is503 && attempt < max503Retries {
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			} else if !is503 && attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		respBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		reqCancel()

		if readErr != nil {
			lastErr = fmt.Errorf("failed to read API response body: %w", readErr)
			log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): %v\n", workerID, attempt, readErr)
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w: status %d, body: %s", ErrAuthentication, resp.StatusCode, string(respBytes))
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, nil)
			if resp.StatusCode == http.StatusTooManyRequests {
				lastErr = fmt.Errorf("%w: status %d, body: %s", ErrRateLimit, resp.StatusCode, bodyStr)
			} else {
				lastErr = fmt.Errorf("%w: status %d, body: %s", ErrAPIServer, resp.StatusCode, bodyStr)
			}
			log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): HTTP status %d\n", workerID, attempt, resp.StatusCode)

			if is503 && attempt < max503Retries {
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			} else if !is503 && attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		if resp.StatusCode != http.StatusOK {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, nil)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("Gemini API returned status %d: %s", resp.StatusCode, bodyStr)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("Gemini API returned unexpected HTTP status %d: %s", resp.StatusCode, bodyStr)
		}

		var geminiResp GeminiGenerateResponse
		if err := json.Unmarshal(respBytes, &geminiResp); err != nil {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, err)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("%w: %v", ErrInvalidResponse, err)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}

		if geminiResp.Error != nil && geminiResp.Error.Message != "" {
			errStr := fmt.Sprintf("%d %s %s", geminiResp.Error.Code, geminiResp.Error.Status, geminiResp.Error.Message)
			is503 := is503Error(geminiResp.Error.Code, errStr, nil)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("Gemini API error (%s): %s", geminiResp.Error.Status, geminiResp.Error.Message)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("Gemini API error (%s): %s", geminiResp.Error.Status, geminiResp.Error.Message)
		}

		if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
			lastErr = ErrEmptyResponse
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		rawText := strings.TrimSpace(geminiResp.Candidates[0].Content.Parts[0].Text)
		if rawText == "" {
			lastErr = ErrEmptyResponse
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		res, parseErr := parseAndValidateOutput(rawText)
		if parseErr != nil {
			return nil, parseErr
		}

		c.reset503Count()
		log.Printf("[PARAPHRASE][Worker-%d] SUCCESS: %s\n", workerID, res.Title)
		return res, nil
	}

	log.Printf("[PARAPHRASE][Worker-%d] FAILED after %d attempts: %v\n", workerID, finalAttempt, lastErr)
	return nil, fmt.Errorf("paraphrase API call failed after %d attempts: %w", finalAttempt, lastErr)
}

func (c *LLMClient) callOpenAICompatible(ctx context.Context, workerID int, userMsg string) (*ParaphraseResult, error) {
	endpoint := c.cfg.BaseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint = endpoint + "/chat/completions"
	}

	reqPayload := ChatCompletionRequest{
		Model: c.cfg.Model,
		Messages: []ChatMessage{
			{Role: "system", Content: SystemPrompt},
			{Role: "user", Content: userMsg},
		},
		Temperature: 0.3,
		ResponseFormat: map[string]interface{}{
			"type": "json_object",
		},
	}

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal LLM request payload: %w", err)
	}

	maxRetries := c.cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = DefaultMaxRetries
	}
	max503Retries := Default503MaxRetries
	if max503Retries < maxRetries {
		max503Retries = maxRetries
	}

	timeout := c.cfg.Timeout

	var lastErr error
	var finalAttempt int
	for attempt := 1; attempt <= max503Retries; attempt++ {
		finalAttempt = attempt
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}

		log.Printf("[PARAPHRASE][Worker-%d] API request attempt %d\n", workerID, attempt)

		baseCtx := context.WithoutCancel(ctx)
		var reqCtx context.Context
		var reqCancel context.CancelFunc
		if timeout > 0 {
			reqCtx, reqCancel = context.WithTimeout(baseCtx, timeout)
		} else {
			reqCtx, reqCancel = baseCtx, func() {}
		}
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if reqErr != nil {
			reqCancel()
			return nil, fmt.Errorf("failed to create HTTP request: %w", reqErr)
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			reqCancel()
			if timeout > 0 && errors.Is(reqCtx.Err(), context.DeadlineExceeded) && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				lastErr = fmt.Errorf("paraphrase API request timed out after %v", timeout)
				log.Printf("[PARAPHRASE][Worker-%d] Timeout after %ds\n", workerID, int(timeout.Seconds()))
			} else if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			} else {
				lastErr = fmt.Errorf("paraphrase API network error: %w", doErr)
				log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): %v\n", workerID, attempt, doErr)
			}

			is503 := is503Error(0, "", doErr)
			if is503 && attempt < max503Retries {
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			} else if !is503 && attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		respBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		reqCancel()

		if readErr != nil {
			lastErr = fmt.Errorf("failed to read API response body: %w", readErr)
			log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): %v\n", workerID, attempt, readErr)
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w: status %d, body: %s", ErrAuthentication, resp.StatusCode, string(respBytes))
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, nil)
			if resp.StatusCode == http.StatusTooManyRequests {
				lastErr = fmt.Errorf("%w: status %d, body: %s", ErrRateLimit, resp.StatusCode, bodyStr)
			} else {
				lastErr = fmt.Errorf("%w: status %d, body: %s", ErrAPIServer, resp.StatusCode, bodyStr)
			}
			log.Printf("[PARAPHRASE][Worker-%d] Article request failed (attempt %d): HTTP status %d\n", workerID, attempt, resp.StatusCode)

			if is503 && attempt < max503Retries {
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			} else if !is503 && attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		if resp.StatusCode != http.StatusOK {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, nil)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("paraphrase API returned status %d: %s", resp.StatusCode, bodyStr)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("paraphrase API returned unexpected HTTP status %d: %s", resp.StatusCode, bodyStr)
		}

		var chatResp ChatCompletionResponse
		if err := json.Unmarshal(respBytes, &chatResp); err != nil {
			bodyStr := string(respBytes)
			is503 := is503Error(resp.StatusCode, bodyStr, err)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("%w: %v", ErrInvalidResponse, err)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}

		if chatResp.Error != nil && chatResp.Error.Message != "" {
			errStr := fmt.Sprintf("%s %s %s", chatResp.Error.Code, chatResp.Error.Type, chatResp.Error.Message)
			is503 := is503Error(0, errStr, nil)
			if is503 && attempt < max503Retries {
				lastErr = fmt.Errorf("paraphrase API error: %s", chatResp.Error.Message)
				if waitErr := c.handle503Backoff(ctx, workerID, attempt); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("paraphrase API error: %s", chatResp.Error.Message)
		}

		if len(chatResp.Choices) == 0 {
			lastErr = ErrEmptyResponse
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		rawContent := strings.TrimSpace(chatResp.Choices[0].Message.Content)
		if rawContent == "" {
			lastErr = ErrEmptyResponse
			if attempt < maxRetries {
				delay := getBackoffDelay(attempt)
				log.Printf("[PARAPHRASE][Worker-%d] Retrying article in %v...\n", workerID, delay)
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				continue
			}
			break
		}

		res, parseErr := parseAndValidateOutput(rawContent)
		if parseErr != nil {
			return nil, parseErr
		}

		c.reset503Count()
		log.Printf("[PARAPHRASE][Worker-%d] SUCCESS: %s\n", workerID, res.Title)
		return res, nil
	}

	log.Printf("[PARAPHRASE][Worker-%d] FAILED after %d attempts: %v\n", workerID, finalAttempt, lastErr)
	return nil, fmt.Errorf("paraphrase API call failed after %d attempts: %w", finalAttempt, lastErr)
}

// parseAndValidateOutput extracts and validates structured title and content.
func parseAndValidateOutput(rawText string) (*ParaphraseResult, error) {
	// Strip markdown code fences if model enclosed JSON in ```json ... ```
	cleaned := strings.TrimSpace(rawText)
	if strings.HasPrefix(cleaned, "```json") {
		cleaned = strings.TrimPrefix(cleaned, "```json")
		cleaned = strings.TrimSuffix(cleaned, "```")
		cleaned = strings.TrimSpace(cleaned)
	} else if strings.HasPrefix(cleaned, "```") {
		cleaned = strings.TrimPrefix(cleaned, "```")
		cleaned = strings.TrimSuffix(cleaned, "```")
		cleaned = strings.TrimSpace(cleaned)
	}

	var rawOutput rawParaphraseOutput
	if err := json.Unmarshal([]byte(cleaned), &rawOutput); err != nil {
		return nil, fmt.Errorf("%w: %v (raw: %s)", ErrInvalidResponse, err, rawText)
	}

	paraphrasedTitle := strings.TrimSpace(rawOutput.Title)
	if paraphrasedTitle == "" {
		return nil, ErrEmptyTitle
	}

	var paragraphs []string

	// Case 1: "paragraphs" slice present
	if len(rawOutput.Paragraphs) > 0 {
		for _, p := range rawOutput.Paragraphs {
			t := strings.TrimSpace(p)
			if t != "" {
				paragraphs = append(paragraphs, t)
			}
		}
	}

	// Case 2: "content" field (can be string or array of strings)
	if len(paragraphs) == 0 && len(rawOutput.Content) > 0 {
		var contentStr string
		if err := json.Unmarshal(rawOutput.Content, &contentStr); err == nil {
			rawParts := strings.Split(contentStr, "\n\n")
			for _, part := range rawParts {
				t := strings.TrimSpace(part)
				if t != "" {
					paragraphs = append(paragraphs, t)
				}
			}
			if len(paragraphs) == 0 && strings.TrimSpace(contentStr) != "" {
				paragraphs = []string{strings.TrimSpace(contentStr)}
			}
		} else {
			var contentArr []string
			if err := json.Unmarshal(rawOutput.Content, &contentArr); err == nil {
				for _, p := range contentArr {
					t := strings.TrimSpace(p)
					if t != "" {
						paragraphs = append(paragraphs, t)
					}
				}
			}
		}
	}

	if len(paragraphs) == 0 {
		return nil, ErrEmptyContent
	}

	return &ParaphraseResult{
		Title:       paraphrasedTitle,
		Description: paragraphs,
	}, nil
}
