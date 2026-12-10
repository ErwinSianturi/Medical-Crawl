package main
import (
    "context"
    "fmt"
    "os"
    "maps-scraper/pkg/imagegen"
)
func main() {
    pb := imagegen.NewAdaptivePromptBuilder(os.Getenv("OPENAI_API_KEY"), "https://litellm.pkc.pub/v1", "glm-5.3")
    res, err := pb.BuildAdaptivePrompt(context.Background(), "Langkah Efektif: RI Diproyeksikan Catat 19 Ribu Orang Meninggal gegara Suhu Panas", "General Health")
    fmt.Println(res, err)
}
