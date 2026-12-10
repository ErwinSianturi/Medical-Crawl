package paraphrase

import (
	"fmt"
	"strings"
)

// SystemPrompt defines the concise, high-efficiency instructions for the LLM paraphraser.
const SystemPrompt = `Anda adalah editor medis profesional. Tugas Anda adalah memparafrase JUDUL dan ISI ARTIKEL kesehatan ke dalam bahasa Indonesia yang alami dan baku.

Aturan Utama:
1. Pertahankan seluruh makna, detail penjelasan, dan fakta medis asli.
2. JANGAN mengubah angka, dosis, statistik, tanggal, nama orang/dokter, lokasi, nama instansi, atau nama obat/alat medis.
3. JANGAN menambahkan fakta baru, opini, atau pengantar/disclaimer AI.
4. Gunakan variasi struktur kalimat dan sinonim yang tepat tanpa mempersingkat artikel secara ekstrem.

Output WAJIB berupa JSON valid murni tanpa markdown/teks ekstra:
{
  "title": "Judul hasil parafrase",
  "content": "Paragraf 1.\n\nParagraf 2."
}`

// BuildUserPrompt constructs a compact user prompt for paraphrasing.
func BuildUserPrompt(title string, description []string) string {
	contentStr := strings.Join(description, "\n\n")
	return fmt.Sprintf("JUDUL ASLI: %s\n\nISI ASLI:\n%s", strings.TrimSpace(title), strings.TrimSpace(contentStr))
}

