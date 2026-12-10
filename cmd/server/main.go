package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"maps-scraper/pkg/api"
	"maps-scraper/pkg/config"
)

func main() {
	// Ensure .env is loaded first before evaluating any configurations
	config.LoadDotEnv()

	defaultPort := config.GetInt("PORT", 8081)
	defaultHost := config.GetString("HOST", "0.0.0.0")
	defaultWebDir := config.GetString("WEB_DIR", "web")
	defaultOutputDir := config.GetString("OUTPUT_DIR", "output")
	defaultDataDir := config.GetString("DATA_DIR", "data")
	defaultImagesDir := config.GetString("IMAGES_DIR", config.GetString("GAMBAR_DIR", "gambar"))

	port := flag.Int("port", defaultPort, "HTTP Server Port")
	host := flag.String("host", defaultHost, "HTTP Server Host Interface")
	webDir := flag.String("web-dir", defaultWebDir, "Directory containing built Web UI frontend assets")
	outputDir := flag.String("output-dir", defaultOutputDir, "Directory for crawled articles JSON output")
	flag.Parse()

	log.Println("================================================================================")
	log.Println("           🏥 MEDICAL ARTICLE CRAWLER — CONTROL CENTER SERVER 🏥                ")
	log.Println("================================================================================")
	log.Printf("[SERVER] Listening on http://%s:%d\n", *host, *port)
	log.Printf("[FRONTEND] Web Directory: %s\n", *webDir)
	log.Printf("[STORAGE] Output Directory: %s\n", *outputDir)
	log.Printf("[STORAGE] Data Directory: %s\n", defaultDataDir)
	log.Printf("[STORAGE] Images Directory: %s\n", defaultImagesDir)
	log.Println("================================================================================")

	// Ensure runtime directories exist
	_ = os.MkdirAll(*webDir, 0755)
	_ = os.MkdirAll(*outputDir, 0755)
	_ = os.MkdirAll(defaultDataDir, 0755)
	_ = os.MkdirAll(defaultImagesDir, 0755)

	// Initialize API Server and sync output directory to controller
	ctrl := api.GetMedicalCrawlerController()
	ctrl.SetOutputDir(*outputDir)

	server := api.NewServer()

	mux := http.NewServeMux()
	server.RegisterRoutes(mux, *webDir)

	httpServer := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", *host, *port),
		Handler: mux,
	}

	// Graceful shutdown channel
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[FATAL] HTTP server error: %v", err)
		}
	}()

	log.Printf("[SUCCESS] Medical Article Crawler online at http://localhost:%d\n", *port)

	<-stopChan
	log.Println("\n[SHUTDOWN] Shutting down Control Center server cleanly...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("[SHUTDOWN] HTTP server shutdown error: %v", err)
	} else {
		log.Println("[SHUTDOWN] HTTP server stopped gracefully.")
	}
	log.Println("[SHUTDOWN] Server stopped successfully.")
}
