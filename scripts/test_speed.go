package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"maps-scraper/pkg/config"
	"maps-scraper/pkg/model"
	"maps-scraper/pkg/paraphrase"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatCompletionRequest struct {
	Model          string                 `json:"model"`
	Messages       []ChatMessage          `json:"messages"`
	Temperature    float64                `json:"temperature"`
	ResponseFormat map[string]interface{} `json:"response_format,omitempty"`
}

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

func main() {
	// Load config silently without printing any env values
	config.LoadDotEnv()
	appCfg := config.LoadAppConfig()

	// Model requested by user
	targetModel := "glm-5.3"

	endpoint := strings.TrimRight(appCfg.ParaphraseAPIURL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint = endpoint + "/chat/completions"
	}

	apiKey := appCfg.ParaphraseAPIKey
	if strings.TrimSpace(apiKey) == "" {
		fmt.Println("❌ ERROR: API Key belum dikonfigurasi.")
		os.Exit(1)
	}

	fmt.Println("=================================================================")
	fmt.Println("         🏥 PENGUJIAN KECEPATAN RESPON API PARAFRASE 🏥          ")
	fmt.Println("=================================================================")
	fmt.Printf("Target Model   : %s\n", targetModel)
	fmt.Printf("Endpoint       : %s\n", endpoint)
	fmt.Println("Batas Waktu    : TANPA BATAS (Unlimited / No Timeout)")
	fmt.Println("=================================================================")

	// Load real test articles
	var testArticles []model.Article
	if data, err := os.ReadFile("output/articles.json"); err == nil {
		var arts []model.Article
		if json.Unmarshal(data, &arts) == nil && len(arts) > 0 {
			testArticles = arts
			fmt.Printf("[INFO] Memuat artikel uji dari output/articles.json (%d artikel tersedia)\n\n", len(testArticles))
		}
	}

	if len(testArticles) == 0 {
		testArticles = []model.Article{
			{
				ID:    "sample_1",
				Title: "Dampak Mengecek Ponsel Langsung Setelah Bangun Tidur Terhadap Jantung",
				Description: model.ArticleDescription{
					"Banyak individu memiliki kebiasaan langsung memeriksa ponsel mereka setelah terbangun dari tidur. Meskipun terlihat tidak berbahaya, perilaku ini berpotensi memicu respons stres yang dapat berdampak pada organ jantung.",
					"Menurut Dr. Sanjeev VK, seorang konsultan kardiologi di Gleneagles Hospital, Chennai, India, secara medis, isu utamanya bukanlah perangkat ponsel itu sendiri, melainkan reaksi yang terjadi pada tubuh dalam beberapa menit awal setelah seseorang bangun tidur.",
					"Dikutip dari Hindustan Times, saat seseorang terbangun, tubuh sebenarnya memerlukan waktu untuk beradaptasi secara bertahap. Pada fase ini, terjadi peningkatan alami kadar kortisol, detak jantung, dan tekanan darah secara perlahan.",
				},
			},
		}
	}

	// Client with NO timeout
	httpClient := &http.Client{
		Timeout: 0, // No timeout!
	}

	// We test 2 articles sequentially without any timeout constraint
	testCount := 2
	if len(testArticles) < testCount {
		testCount = len(testArticles)
	}

	for i := 0; i < testCount; i++ {
		art := testArticles[i]
		inputWordCount := len(strings.Fields(art.Title))
		for _, p := range art.Description {
			inputWordCount += len(strings.Fields(p))
		}

		userMsg := paraphrase.BuildUserPrompt(art.Title, art.Description)
		payload := ChatCompletionRequest{
			Model: targetModel,
			Messages: []ChatMessage{
				{Role: "system", Content: paraphrase.SystemPrompt},
				{Role: "user", Content: userMsg},
			},
			Temperature: 0.3,
			ResponseFormat: map[string]interface{}{
				"type": "json_object",
			},
		}

		reqBodyBytes, err := json.Marshal(payload)
		if err != nil {
			fmt.Printf("❌ Gagal membuat payload: %v\n", err)
			continue
		}

		fmt.Printf("-----------------------------------------------------------------\n")
		fmt.Printf("[Uji %d/%d] Mengirim artikel:\n", i+1, testCount)
		fmt.Printf("Judul Asli : \"%s\"\n", art.Title)
		fmt.Printf("Panjang    : ±%d kata\n", inputWordCount)
		fmt.Printf("Memulai request ke %s (menunggu respon sampai selesai)...\n", targetModel)

		startTime := time.Now()

		// Context without deadline
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, bytes.NewReader(reqBodyBytes))
		if err != nil {
			fmt.Printf("❌ Gagal membuat request: %v\n", err)
			continue
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)

		resp, err := httpClient.Do(req)
		if err != nil {
			elapsed := time.Since(startTime)
			fmt.Printf("❌ Gagal koneksi: %v (waktu berjalan: %.2f detik)\n", err, elapsed.Seconds())
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		totalElapsed := time.Since(startTime)

		if readErr != nil {
			fmt.Printf("❌ Gagal membaca body respon: %v (waktu: %.2f detik)\n", readErr, totalElapsed.Seconds())
			continue
		}

		fmt.Printf("Status HTTP : %d %s\n", resp.StatusCode, resp.Status)
		fmt.Printf("Total Waktu : %.2f detik (%.2f menit)\n", totalElapsed.Seconds(), totalElapsed.Minutes())

		if resp.StatusCode != http.StatusOK {
			fmt.Printf("❌ Error response body: %s\n", string(respBody))
			continue
		}

		var chatResp ChatCompletionResponse
		if err := json.Unmarshal(respBody, &chatResp); err != nil {
			fmt.Printf("❌ Gagal decode JSON ChatCompletion: %v\nRaw:\n%s\n", err, string(respBody))
			continue
		}

		if chatResp.Error != nil && chatResp.Error.Message != "" {
			fmt.Printf("❌ API returned error: %s\n", chatResp.Error.Message)
			continue
		}

		if len(chatResp.Choices) == 0 {
			fmt.Println("❌ API response tidak memiliki choices.")
			continue
		}

		content := chatResp.Choices[0].Message.Content
		var parsed struct {
			Title   string `json:"title"`
			Content string `json:"content"`
		}

		outWords := 0
		if err := json.Unmarshal([]byte(content), &parsed); err == nil && parsed.Title != "" {
			outWords = len(strings.Fields(parsed.Title)) + len(strings.Fields(parsed.Content))
			fmt.Println("✅ HASIL PARAFRASE BERHASIL:")
			fmt.Printf("   Judul Baru: \"%s\"\n", parsed.Title)
			fmt.Printf("   Panjang Hasil: %d kata\n", outWords)
			if totalElapsed.Seconds() > 0 {
				wps := float64(outWords) / totalElapsed.Seconds()
				fmt.Printf("   Kecepatan: ~%.2f kata/detik\n", wps)
			}
		} else {
			outWords = len(strings.Fields(content))
			fmt.Printf("✅ Respons diterima (non-strict JSON):\n%s\n", content)
		}
		fmt.Printf("-----------------------------------------------------------------\n\n")
	}

	fmt.Println("=================================================================")
	fmt.Println("                     PENGUJIAN SELESAI                           ")
	fmt.Println("=================================================================")
}
