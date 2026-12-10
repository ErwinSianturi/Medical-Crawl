package imagegen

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
	"time"
)

var (
	ErrMissingAPIURL    = errors.New("image generation API URL is not configured (check IMAGE_GENERATION_API_URL in .env)")
	ErrMissingAPIKey    = errors.New("image generation API key is not configured (check IMAGE_GENERATION_API_KEY in .env)")
	ErrEmptyPrompt      = errors.New("image generation prompt is empty")
	ErrEmptyResponse    = errors.New("image generation API returned an empty response body")
	ErrUnauthorized     = errors.New("image generation API unauthorized (check IMAGE_GENERATION_API_KEY)")
	ErrAPIFailure       = errors.New("image generation API request failed")
	ErrNonSuccessStatus = errors.New("image generation API returned non-200 HTTP status")
)

// RequestPayload represents the JSON body sent to the Image Generation API endpoint.
type RequestPayload struct {
	Prompt string `json:"prompt"`
}

// ErrorResponse represents the JSON error returned by the Image Generation API on failure.
type ErrorResponse struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

// Client interacts with the self-hosted image generation REST API.
type Client struct {
	cfg        Config
	httpClient *http.Client
}

// NewClient creates an initialized Client instance.
func NewClient(cfg Config, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: cfg.Timeout,
		}
	}
	return &Client{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

// GenerateImage sends a prompt to the image generation API.
func (c *Client) GenerateImage(ctx context.Context, prompt string) ([]byte, error) {
	return c.GenerateImageWithWorker(ctx, 1, prompt)
}

// GenerateImageWithWorker sends a prompt tagged with worker ID for structured logging.
func (c *Client) GenerateImageWithWorker(ctx context.Context, workerID int, prompt string) ([]byte, error) {
	trimmedPrompt := strings.TrimSpace(prompt)
	if trimmedPrompt == "" {
		return nil, ErrEmptyPrompt
	}

	apiURL := strings.TrimSpace(c.cfg.APIURL)
	if apiURL == "" {
		return nil, ErrMissingAPIURL
	}

	apiKey := strings.TrimSpace(c.cfg.APIKey)
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}

	maxRetries := c.cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 1
	}

	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if attempt > 1 {
			backoff := time.Duration(attempt-1) * 2 * time.Second
			log.Printf("[IMAGE][Worker-%d] Retrying generation (attempt %d/%d) after %v...", workerID, attempt, maxRetries, backoff)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		imageBytes, shouldRetry, err := c.doRequest(ctx, workerID, apiURL, apiKey, trimmedPrompt)
		if err == nil {
			return imageBytes, nil
		}

		lastErr = err
		if !shouldRetry {
			log.Printf("[IMAGE][Worker-%d] Non-retryable error: %v", workerID, err)
			break
		}
	}

	return nil, fmt.Errorf("%w after %d attempts: %v", ErrAPIFailure, maxRetries, lastErr)
}

func (c *Client) doRequest(ctx context.Context, workerID int, apiURL, apiKey, prompt string) ([]byte, bool, error) {
	reqBody, err := json.Marshal(RequestPayload{
		Prompt: prompt,
	})
	if err != nil {
		return nil, false, fmt.Errorf("failed to marshal request payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, false, fmt.Errorf("failed to construct HTTP request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("User-Agent", "Medical-Crawler-ImageGen/1.0")

	log.Printf("[IMAGE][Worker-%d] Sending generation request to API endpoint...", workerID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Network errors, timeouts, connection drops are transient and retryable
		return nil, true, fmt.Errorf("HTTP transport error: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, fmt.Errorf("failed reading response stream: %w", err)
	}

	// Status checks
	if resp.StatusCode == http.StatusOK {
		if len(bodyBytes) == 0 {
			return nil, true, ErrEmptyResponse
		}
		return bodyBytes, false, nil
	}

	// Parse potential error details
	var errResp ErrorResponse
	_ = json.Unmarshal(bodyBytes, &errResp)
	errMsg := errResp.Error
	if errResp.Details != "" {
		errMsg = fmt.Sprintf("%s (%s)", errResp.Error, errResp.Details)
	}
	if errMsg == "" {
		errMsg = string(bodyBytes)
		if len(errMsg) > 200 {
			errMsg = errMsg[:200] + "..."
		}
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, false, fmt.Errorf("%w: HTTP %d (%s)", ErrUnauthorized, resp.StatusCode, errMsg)
	case http.StatusBadRequest:
		return nil, false, fmt.Errorf("invalid request payload (HTTP 400): %s", errMsg)
	case http.StatusTooManyRequests:
		// Rate limited: retryable
		return nil, true, fmt.Errorf("rate limited (HTTP 429): %s", errMsg)
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		// Cloudflare Workers AI temporary server issue: retryable
		return nil, true, fmt.Errorf("server error (HTTP %d): %s", resp.StatusCode, errMsg)
	default:
		return nil, false, fmt.Errorf("%w: HTTP %d (%s)", ErrNonSuccessStatus, resp.StatusCode, errMsg)
	}
}
