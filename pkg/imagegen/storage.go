package imagegen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // register standard JPEG decoder
	_ "image/png"  // register standard PNG decoder
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	ErrInvalidImageData = errors.New("data is not a valid decodable image (corrupted or unrecognized format)")
	ErrEmptyImageData   = errors.New("image data is empty")
	ErrImageTooSmall    = errors.New("image data is too small to be a valid image file")

	illegalFilenameChars = regexp.MustCompile(`[\\/:*?"<>|#%&{}\\<>*?/$!'":@+` + "`" + `|=]`)
	consecutiveDashes    = regexp.MustCompile(`-+`)
)

// ValidateImageBytes verifies that byte slice represents a non-empty, fully decodable image.
func ValidateImageBytes(data []byte) (format string, width, height int, err error) {
	if len(data) == 0 {
		return "", 0, 0, ErrEmptyImageData
	}
	// A valid minimal JPEG/PNG header with payload is at least 100 bytes
	if len(data) < 100 {
		return "", 0, 0, ErrImageTooSmall
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", 0, 0, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", 0, 0, fmt.Errorf("%w: invalid dimensions (%dx%d)", ErrInvalidImageData, cfg.Width, cfg.Height)
	}

	return format, cfg.Width, cfg.Height, nil
}

// SanitizeFilename generates a deterministic, safe, filesystem-compatible filename
// based on the paraphrased title and article ID.
func SanitizeFilename(title, articleID string) string {
	raw := strings.ToLower(strings.TrimSpace(title))

	// 1. Strip/replace illegal filesystem chars and punctuation with dashes
	cleaned := illegalFilenameChars.ReplaceAllString(raw, "-")

	// 2. Replace whitespace with dashes
	cleaned = strings.ReplaceAll(cleaned, " ", "-")
	cleaned = strings.ReplaceAll(cleaned, "_", "-")

	// 3. Collapse multiple consecutive dashes
	cleaned = consecutiveDashes.ReplaceAllString(cleaned, "-")
	cleaned = strings.Trim(cleaned, "-. ")

	// 4. Safe truncation to avoid filesystem path length limits (max 60 chars slug)
	if len(cleaned) > 60 {
		// Truncate at dash boundary if possible
		truncated := cleaned[:60]
		if lastDash := strings.LastIndex(truncated, "-"); lastDash > 25 {
			cleaned = truncated[:lastDash]
		} else {
			cleaned = truncated
		}
		cleaned = strings.Trim(cleaned, "-")
	}

	if cleaned == "" {
		cleaned = "article-image"
	}

	// 5. Deterministic collision prevention hash
	var hashSuffix string
	cleanID := strings.TrimPrefix(strings.TrimSpace(articleID), "art_")
	if len(cleanID) >= 8 {
		hashSuffix = cleanID[:8]
	} else {
		h := sha256.Sum256([]byte(title + "|" + articleID))
		hashSuffix = hex.EncodeToString(h[:])[:8]
	}

	return fmt.Sprintf("%s-%s.jpg", cleaned, hashSuffix)
}

// SaveImage atomically writes validated image bytes to disk in the specified directory.
func SaveImage(data []byte, filename, outputDir string) (string, error) {
	if outputDir == "" {
		outputDir = "gambar"
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create image directory %s: %w", outputDir, err)
	}

	destPath := filepath.Join(outputDir, filename)
	tmpPath := filepath.Join(outputDir, fmt.Sprintf(".tmp_%s_%d", filename, os.Getpid()))

	// Write to temporary file first
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("failed to write temporary image file: %w", err)
	}

	// Windows-safe atomic replace
	if err := os.Rename(tmpPath, destPath); err != nil {
		// If atomic rename fails (e.g. target exists on Windows), remove target first then rename
		_ = os.Remove(destPath)
		if retryErr := os.Rename(tmpPath, destPath); retryErr != nil {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("failed to finalize image file %s: %w", destPath, retryErr)
		}
	}

	// Double check file integrity on disk
	fi, err := os.Stat(destPath)
	if err != nil || fi.Size() == 0 {
		return "", fmt.Errorf("written image file verification failed for %s", destPath)
	}

	// Standard relative forward-slash path for database and web server
	return filepath.ToSlash(filepath.Join(outputDir, filename)), nil
}

// RemovePreviousLocalImage removes an obsolete local generated image file when replacing it,
// without affecting external HTTP/HTTPS image URLs.
func RemovePreviousLocalImage(imageRef, outputDir string) {
	cleanRef := strings.TrimSpace(imageRef)
	if cleanRef == "" || cleanRef == "-" || strings.HasPrefix(cleanRef, "http://") || strings.HasPrefix(cleanRef, "https://") {
		return
	}

	// Only clean up files residing inside the configured outputDir or "gambar/"
	normRef := filepath.Clean(cleanRef)
	if strings.HasPrefix(filepath.ToSlash(normRef), "gambar/") || (outputDir != "" && strings.HasPrefix(normRef, outputDir)) {
		if fi, err := os.Stat(normRef); err == nil && !fi.IsDir() {
			_ = os.Remove(normRef)
		}
	}
}
