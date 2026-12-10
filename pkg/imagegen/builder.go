package imagegen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// AdaptivePromptBuilder dynamically generates image prompts using an LLM.
type AdaptivePromptBuilder struct {
	llmAPIKey  string
	llmAPIURL  string
	llmModel   string
	httpClient *http.Client
}

// NewAdaptivePromptBuilder initializes the builder.
func NewAdaptivePromptBuilder(apiKey, apiURL, model string) *AdaptivePromptBuilder {
	return &AdaptivePromptBuilder{
		llmAPIKey:  apiKey,
		llmAPIURL:  apiURL,
		llmModel:   model,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// VisualBrief represents the structured JSON output from the LLM.
type VisualBrief struct {
	MainSubject      string `json:"main_subject"`
	FinalPromptScene string `json:"final_prompt_scene"`
}

// BuildAdaptivePrompt calls the LLM to generate a descriptive scene prompt.
func (b *AdaptivePromptBuilder) BuildAdaptivePrompt(ctx context.Context, title string, category string) (string, error) {
	if strings.TrimSpace(b.llmAPIKey) == "" || strings.TrimSpace(b.llmAPIURL) == "" {
		// Fallback to legacy
		return BuildImagePrompt(title, category), nil
	}

	systemPrompt := `You are an expert AI Vector Illustration Designer and Prompt Builder.
Your task is to analyze a medical/health article title and generate a simple description for an educational flat vector illustration (similar to a modern, minimalist wikiHow illustration, but cleaner).

Rules for the Visual Brief:
1. The result MUST be a description of a SINGLE simple scene showing an activity, condition, or situation with 1 or 2 supporting objects to provide context.
2. DO NOT use complex scenes, detailed backgrounds, or realistic lighting. The composition must be simple and easy to understand at a glance.
3. If the article is about a health condition or disease, show a simple representation of the condition/symptom (e.g., someone coughing, holding their head) rather than abstract symbols.
4. If the article is about an action (e.g., protecting a child from ash), show the action (e.g., a child wearing a mask).
5. "Anti-Repetition": Ensure your new visual concept is DISTINCT from the previously used concepts.
6. AVOID realistic faces (keep them simple/faceless), complex hands/fingers, text, watermarks, or logos.
7. Contextual Accuracy: If the topic is about pregnancy, maternity, or women's health, you MUST explicitly specify "a faceless woman" (not "a faceless person") to prevent the image generator from defaulting to a male figure.

You MUST respond strictly in the following JSON format:
{
    "main_subject": "Identify the core subject and their action (e.g., 'a faceless person exercising')",
    "final_prompt_scene": "a simple minimalist educational flat vector illustration of [main subject] with [supporting elements]"
}`

	userMsg := title
	if category != "" {
		userMsg += " (Category: " + category + ")"
	}

	reqPayload := map[string]interface{}{
		"model": b.llmModel,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userMsg},
		},
		"temperature": 0.7,
		"response_format": map[string]string{
			"type": "json_object",
		},
	}

	endpoint := strings.TrimRight(b.llmAPIURL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}

	reqBody, _ := json.Marshal(reqPayload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return BuildImagePrompt(title, category), err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.llmAPIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return BuildImagePrompt(title, category), err
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Printf("LLM API Error %d: %s", resp.StatusCode, string(bodyBytes))
		return BuildImagePrompt(title, category), fmt.Errorf("API error %d", resp.StatusCode)
	}

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.Unmarshal(bodyBytes, &chatResp); err != nil {
		return BuildImagePrompt(title, category), err
	}

	if len(chatResp.Choices) == 0 {
		return BuildImagePrompt(title, category), fmt.Errorf("empty choices")
	}

	content := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	if strings.HasPrefix(content, "```json") {
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimSuffix(content, "```")
		content = strings.TrimSpace(content)
	}

	var brief VisualBrief
	if err := json.Unmarshal([]byte(content), &brief); err != nil {
		return BuildImagePrompt(title, category), err
	}

	if brief.FinalPromptScene == "" {
		return BuildImagePrompt(title, category), fmt.Errorf("empty scene")
	}

	// Make sure we add stylistic prefix/suffix like legacy did
	return formatPrompt(brief.FinalPromptScene), nil
}
