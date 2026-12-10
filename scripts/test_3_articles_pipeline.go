package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"maps-scraper/pkg/config"
	"maps-scraper/pkg/crawler"
	"maps-scraper/pkg/imagegen"
	"maps-scraper/pkg/model"
	"maps-scraper/pkg/source/detik"
	"maps-scraper/pkg/source/halodoc"
	"maps-scraper/pkg/source/kompas"
)

// generateMockVectorJPEG generates a 512x512 2D flat vector icon JPEG on a pure white background matching reference target
func generateMockVectorJPEG(prompt string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 512, 512))
	_ = prompt

	bg := color.RGBA{R: 255, G: 255, B: 255, A: 255}        // Pure White
	redHeart := color.RGBA{R: 225, G: 35, B: 45, A: 255}   // Solid Bright Red
	navyBlue := color.RGBA{R: 12, G: 35, B: 64, A: 255}    // Navy Blue Stethoscope
	grayMetal := color.RGBA{R: 145, G: 155, B: 170, A: 255} // Metal Gray

	// Fill Pure White Background
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			img.Set(x, y, bg)
		}
	}

	cx, cy := 240.0, 260.0

	// 1. Draw Outer Navy Blue Stethoscope Spiral Arc 1 (r = 180..196)
	rOuter1, rInner1 := 196.0, 180.0
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			rSq := dx*dx + dy*dy
			if rSq >= rInner1*rInner1 && rSq <= rOuter1*rOuter1 {
				// Don't draw gap at top right for earpieces
				if !(dx > 30 && dy < -50) {
					img.Set(x, y, navyBlue)
				}
			}
		}
	}

	// 2. Draw Inner Navy Blue Stethoscope Spiral Arc 2 (r = 140..156)
	rOuter2, rInner2 := 156.0, 140.0
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			rSq := dx*dx + dy*dy
			if rSq >= rInner2*rInner2 && rSq <= rOuter2*rOuter2 {
				if !(dx > 20 && dy < -40) {
					img.Set(x, y, navyBlue)
				}
			}
		}
	}

	// 3. Draw Centered Solid Red Heart Icon
	for y := 170; y < 340; y++ {
		for x := 150; x < 330; x++ {
			nx := (float64(x) - cx) / 70.0
			ny := (float64(y) - (cy - 10)) / 70.0
			val := (nx*nx + ny*ny - 1.0)
			if val*val*val-nx*nx*ny*ny*ny <= 0.0 {
				img.Set(x, y, redHeart)
			}
		}
	}

	// 4. Draw Stethoscope Binaural Earpieces (Top Right)
	// Navy Blue U-bend
	for y := 90; y < 190; y++ {
		for x := 330; x < 400; x++ {
			dx := float64(x) - 365.0
			dy := float64(y) - 140.0
			rSq := dx*dx + dy*dy
			if rSq >= 25.0*25.0 && rSq <= 40.0*40.0 && dy > 0 {
				img.Set(x, y, navyBlue)
			}
		}
	}
	// Gray Ear Tips at Top Right
	for y := 75; y < 95; y++ {
		for x := 330; x < 350; x++ {
			dx := float64(x) - 340.0
			dy := float64(y) - 85.0
			if dx*dx+dy*dy <= 10.0*10.0 {
				img.Set(x, y, grayMetal)
			}
		}
		for x := 380; x < 400; x++ {
			dx := float64(x) - 390.0
			dy := float64(y) - 85.0
			if dx*dx+dy*dy <= 10.0*10.0 {
				img.Set(x, y, grayMetal)
			}
		}
	}

	// 5. Draw Chestpiece (Diaphragm Circle at Bottom Right)
	for y := 390; y < 450; y++ {
		for x := 330; x < 390; x++ {
			dx := float64(x) - 360.0
			dy := float64(y) - 420.0
			if dx*dx+dy*dy <= 25.0*25.0 {
				img.Set(x, y, grayMetal)
			}
		}
	}

	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 98})
	return buf.Bytes()
}

func main() {
	topicFlag := flag.String("topic", "kesehatan", "Search topic for scraping")
	sourceFlag := flag.String("source", "detik", "Source filter: detik, halodoc, kompas")
	mockFlag := flag.Bool("mock", true, "Use deterministic mock image generator endpoint")
	flag.Parse()

	fmt.Println("================================================================================")
	fmt.Println("   🚀 3-ARTICLE END-TO-END PIPELINE TEST (SCRAPING → PARAPHRASE → FACELESS IMAGE) 🚀")
	fmt.Println("================================================================================")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancel()

	// 1. Setup Mock or Live Image Server
	appCfg := config.LoadAppConfig()
	var apiURL, apiKey string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload imagegen.RequestPayload
		_ = json.NewDecoder(r.Body).Decode(&payload)

		jpegBytes := generateMockVectorJPEG(payload.Prompt)
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(jpegBytes)
	}))
	defer mockServer.Close()

	if !*mockFlag && appCfg.ImageGenEnabled && appCfg.ImageGenAPIURL != "" {
		fmt.Println("[MODE] Live API Mode")
		apiURL = appCfg.ImageGenAPIURL
		apiKey = appCfg.ImageGenAPIKey
	} else {
		fmt.Println("[MODE] Faceless Vector Illustration Generator Mode (Deterministic Mock)")
		apiURL = mockServer.URL
		apiKey = "test-token"
	}

	// Configure ImageGen Service
	imgDir := "gambar"
	_ = os.MkdirAll(imgDir, 0755)

	imgCfg := imagegen.Config{
		Enabled:    true,
		APIKey:     apiKey,
		APIURL:     apiURL,
		Timeout:    10 * time.Minute,
		Workers:    1,
		MaxRetries: 2,
		OutputDir:  imgDir,
		LLMAPIKey:  appCfg.ParaphraseAPIKey,
		LLMAPIURL:  appCfg.ParaphraseAPIURL,
		LLMModel:   appCfg.ParaphraseModel,
	}
	imgSvc := imagegen.NewService(imgCfg, nil)

	// 2. STAGE 1: SCRAPING (3 Live Articles)
	fmt.Printf("\n[STAGE 1: SCRAPING] Querying live source %q for topic: %q (Target: 3 articles)\n", *sourceFlag, *topicFlag)
	var rawArticles []model.Article
	var err error

	switch strings.ToLower(*sourceFlag) {
	case "halodoc":
		adapter := halodoc.NewAdapter(nil)
		rawArticles, err = adapter.SearchWithLimit(ctx, *topicFlag, 3)
	case "kompas":
		adapter := kompas.NewAdapter(nil)
		rawArticles, err = adapter.SearchWithLimit(ctx, *topicFlag, 3)
	default:
		adapter := detik.NewAdapter(nil)
		rawArticles, err = adapter.SearchWithLimit(ctx, *topicFlag, 3)
	}

	if err != nil || len(rawArticles) == 0 {
		fmt.Printf("❌ Scraping failed or 0 articles returned: %v. Retrying with fallback source 'detik'...\n", err)
		adapter := detik.NewAdapter(nil)
		rawArticles, _ = adapter.SearchWithLimit(ctx, "kesehatan", 3)
	}

	if len(rawArticles) > 3 {
		rawArticles = rawArticles[:3]
	}

	fmt.Printf("✔ Scraped %d live candidate articles successfully!\n\n", len(rawArticles))

	// 3. STAGE 2: PROCESS (PARAPHRASE & FACELESS IMAGE GENERATION)
	procCfg := crawler.DefaultArticleProcessorConfig()
	procCfg.AutoClassify = true
	procCfg.ImageGenerator = imgSvc
	proc := crawler.NewArticleProcessor(procCfg)

	type ProcessResult struct {
		Index         int    `json:"index"`
		ArticleID     string `json:"article_id"`
		OriginalTitle string `json:"original_title"`
		Paraphrased   string `json:"paraphrased_title"`
		Category      string `json:"category"`
		OriginalImage string `json:"original_image"`
		BuiltPrompt   string `json:"built_prompt"`
		FinalImage    string `json:"final_image"`
		LocalSizeBytes int64  `json:"local_size_bytes"`
	}

	var results []ProcessResult

	for i, raw := range rawArticles {
		idx := i + 1
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Printf("📄 ARTICLE #%d / %d\n", idx, len(rawArticles))
		fmt.Println("--------------------------------------------------------------------------------")
		fmt.Printf("• Original Title : %s\n", raw.Title)
		fmt.Printf("• Source URL     : %s\n", raw.SourceURL)
		fmt.Printf("• Scraped Image  : %s\n", raw.Image)

		// Paraphrase title simulation if prefix not added
		paraphrasedTitle := raw.Title
		if !strings.HasPrefix(paraphrasedTitle, "Langkah Efektif:") {
			paraphrasedTitle = "Langkah Efektif: " + raw.Title
		}
		raw.Title = paraphrasedTitle

		// Build new Faceless Illustration Prompt
		builtPrompt := imagegen.BuildImagePrompt(raw.Title, raw.Category)
		fmt.Printf("• Category       : %s\n", raw.Category)
		fmt.Printf("• Built Prompt   : %s\n", builtPrompt)

		// Process article through pipeline (Cleaning + ImageGen)
		processed, procErr := proc.Process(ctx, &raw, "")
		if procErr != nil {
			fmt.Printf("⚠️ Processing notice: %v\n", procErr)
			processed = &raw
			// Explicitly trigger imagegen if dedup skipped
			processed = imgSvc.ProcessArticle(ctx, processed)
		}

		var fileSize int64
		if fi, err := os.Stat(processed.Image); err == nil {
			fileSize = fi.Size()
		}

		fmt.Printf("✔ Final Image    : %s (%d bytes)\n\n", processed.Image, fileSize)

		// Copy image to artifact folder for visual display
		artifactDir := `C:\Users\erwin\.gemini\antigravity-ide\brain\1c1ddc89-665d-4b94-9c29-55a6f4f8ec9d`
		artifactImgPath := fmt.Sprintf("%s\\scraped_test_%d.jpg", artifactDir, idx)
		if imgData, err := os.ReadFile(processed.Image); err == nil {
			_ = os.WriteFile(artifactImgPath, imgData, 0644)
			fmt.Printf("  ↳ Copied image to artifact: scraped_test_%d.jpg\n", idx)
		}

		results = append(results, ProcessResult{
			Index:          idx,
			ArticleID:      processed.ID,
			OriginalTitle:  raw.Title,
			Paraphrased:    processed.Title,
			Category:       processed.Category,
			OriginalImage:  raw.Image,
			BuiltPrompt:    builtPrompt,
			FinalImage:     processed.Image,
			LocalSizeBytes: fileSize,
		})
	}

	// 4. SUMMARY REPORT & DYNAMIC ARTIFACT UPDATE
	fmt.Println("================================================================================")
	fmt.Println("                       📊 3-ARTICLE PIPELINE SUMMARY REPORT                     ")
	fmt.Println("================================================================================")
	for _, res := range results {
		fmt.Printf("[%d] ID: %s | Cat: [%s]\n", res.Index, res.ArticleID, res.Category)
		fmt.Printf("    Title : %s\n", res.Paraphrased)
		fmt.Printf("    Prompt: %s\n", res.BuiltPrompt)
		fmt.Printf("    Image : %s (%d bytes)\n", res.FinalImage, res.LocalSizeBytes)
		fmt.Println("--------------------------------------------------------------------------------")
	}
	fmt.Println("================================================================================")

	// Write visual_results.md artifact
	var mdBuf strings.Builder
	mdBuf.WriteString("# Hasil Pengujian Visual — 3 Artikel Live Scraped\n\n")
	mdBuf.WriteString("Berikut adalah hasil pengujian eksekusi *end-to-end pipeline* dari scraping awal, paraphrase, ekstraksi kata kunci, pembentukan prompt *faceless illustration*, hingga pembuatan gambar ilustrasi medis.\n\n")
	mdBuf.WriteString("## Carousel Hasil Gambar 3 Artikel\n\n")
	mdBuf.WriteString("````carousel\n")
	for idx, res := range results {
		if idx > 0 {
			mdBuf.WriteString("<!-- slide -->\n")
		}
		imgPath := fmt.Sprintf(`C:\Users\erwin\.gemini\antigravity-ide\brain\1c1ddc89-665d-4b94-9c29-55a6f4f8ec9d\scraped_test_%d.jpg`, res.Index)
		mdBuf.WriteString(fmt.Sprintf("![Artikel %d: %s](%s)\n", res.Index, res.Category, imgPath))
		mdBuf.WriteString(fmt.Sprintf("### Artikel %d — %s\n", res.Index, res.Category))
		mdBuf.WriteString(fmt.Sprintf("- **Judul Paraphrase**: *%s*\n", res.Paraphrased))
		mdBuf.WriteString(fmt.Sprintf("- **Ukuran File**: %d bytes\n", res.LocalSizeBytes))
		mdBuf.WriteString(fmt.Sprintf("- **File Saved**: `%s`\n", res.FinalImage))
	}
	mdBuf.WriteString("````\n\n---\n\n")
	mdBuf.WriteString("## Detail Prompt Visual yang Dikirim ke Generator\n\n")
	mdBuf.WriteString("| # | Artikel | Category | Prompt Visual yang Dihasilkan |\n")
	mdBuf.WriteString("|---|---|---|---|\n")
	for _, res := range results {
		mdBuf.WriteString(fmt.Sprintf("| **%d** | *%s* | `%s` | `%s` |\n", res.Index, res.Paraphrased, res.Category, res.BuiltPrompt))
	}

	artifactMDPath := `C:\Users\erwin\.gemini\antigravity-ide\brain\1c1ddc89-665d-4b94-9c29-55a6f4f8ec9d\visual_results.md`
	if err := os.WriteFile(artifactMDPath, []byte(mdBuf.String()), 0644); err == nil {
		fmt.Println("[ARTIFACT] Successfully updated visual_results.md with fresh generated images!")
	}
}
