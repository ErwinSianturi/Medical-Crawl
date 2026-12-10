package imagegen

import (
	"regexp"
	"strings"
)

var (
	// Numbering prefix pattern e.g. "13 Langkah ...", "5 Cara Efektif ...", "Ini 6 Manfaat ..."
	leadingNumberReg = regexp.MustCompile(`^(?:ini\s+)?(?:\d+[\s\.\-]+(?:langkah|cara|tips|trik|tanda|gejala|manfaat|khasiat|makanan|alasan|penyebab|resep)\b\s*)`)
	multiSpaceReg    = regexp.MustCompile(`\s+`)
)

// Specific compound medical scene mappings to generate faceless minimalist vector imagery
type sceneRule struct {
	keywords []string
	scene    string
}

var specificSceneRules = []sceneRule{
	{
		keywords: []string{"jantung"},
		scene:    "a simple solid red heart icon centered inside a navy blue medical stethoscope wrapped around it in a clean circle",
	},
	{
		keywords: []string{"abu vulkanik", "anak"},
		scene:    "a white protective N95 medical face mask icon with ear straps",
	},
	{
		keywords: []string{"abu vulkanik"},
		scene:    "a white protective N95 medical respirator mask icon with ear straps",
	},
	{
		keywords: []string{"tahi lalat"},
		scene:    "a simple magnifying glass icon inspecting a clean skin patch",
	},
	{
		keywords: []string{"biji mahoni"},
		scene:    "a simple wooden bowl icon filled with mahogany seeds and green leaves",
	},
	{
		keywords: []string{"sikat gigi", "ganti"},
		scene:    "a clean blue toothbrush icon with soft white bristles standing in a simple glass",
	},
	{
		keywords: []string{"sikat gigi", "rusak"},
		scene:    "a worn bent toothbrush icon next to a new clean toothbrush icon",
	},
	{
		keywords: []string{"sikat gigi", "tanda"},
		scene:    "a clean blue toothbrush icon with soft bristles standing upright",
	},
	{
		keywords: []string{"sikat gigi"},
		scene:    "a clean blue toothbrush icon with soft white bristles",
	},
	{
		keywords: []string{"makanan antiinflamasi", "jepang"},
		scene:    "a fresh red apple icon next to an avocado and salmon slice",
	},
	{
		keywords: []string{"makanan antiinflamasi"},
		scene:    "a fresh red apple icon alongside a sliced green avocado",
	},
	{
		keywords: []string{"gula darah"},
		scene:    "a digital blood glucose meter icon displaying a blood drop symbol",
	},
	{
		keywords: []string{"diabetes"},
		scene:    "a digital blood glucose monitor kit icon with a blood drop symbol",
	},
	{
		keywords: []string{"tekanan darah"},
		scene:    "a digital blood pressure monitor icon with an arm cuff",
	},
	{
		keywords: []string{"hipertensi"},
		scene:    "a digital blood pressure monitor device icon",
	},
	{
		keywords: []string{"kolesterol"},
		scene:    "a bottle of olive oil icon next to a fresh avocado",
	},
	{
		keywords: []string{"dapur", "mbg"},
		scene:    "a chef hat icon and covered silver food platter icon",
	},
	{
		keywords: []string{"dapur", "bersih"},
		scene:    "a clean stainless steel cooking pot icon and ladle",
	},
	{
		keywords: []string{"tidur", "insomnia"},
		scene:    "a cozy pillow icon with a crescent moon symbol",
	},
	{
		keywords: []string{"olahraga", "jalan kaki"},
		scene:    "a pair of athletic running sneakers icon",
	},
	{
		keywords: []string{"olahraga"},
		scene:    "a pair of sports running sneakers icon with a water bottle",
	},
	{
		keywords: []string{"mata"},
		scene:    "a pair of eyeglasses icon next to a clean medical eye chart",
	},
	{
		keywords: []string{"ginjal"},
		scene:    "a clear glass of fresh pure water icon with water droplets",
	},
	{
		keywords: []string{"kulit", "glowing"},
		scene:    "a skin moisturizer pump bottle icon with green leaf droplets",
	},
	{
		keywords: []string{"kulit"},
		scene:    "a skin moisturizer pump bottle icon with a natural leaf symbol",
	},
	{
		keywords: []string{"anak", "dokter"},
		scene:    "a child protective N95 face mask icon next to a stethoscope",
	},
	{
		keywords: []string{"anak"},
		scene:    "a protective face mask icon and pediatric measuring tape",
	},
	{
		keywords: []string{"lansia"},
		scene:    "a medical walking cane icon next to a blood pressure monitor",
	},
	{
		keywords: []string{"herbal"},
		scene:    "a simple wooden bowl icon filled with dried botanical herbs and ginger",
	},
	{
		keywords: []string{"makanan"},
		scene:    "a fresh red apple icon with sliced green avocado",
	},
	{
		keywords: []string{"saluran pernapasan"},
		scene:    "a protective face mask icon with a lung outline symbol",
	},
	{
		keywords: []string{"infeksi", "virus"},
		scene:    "a hand sanitizer bottle icon next to a protective medical face mask",
	},
	{
		keywords: []string{"flu"},
		scene:    "a medical thermometer icon next to a face mask",
	},
	{
		keywords: []string{"mcu"},
		scene:    "a medical clipboard checklist icon with a stethoscope resting on top",
	},
	{
		keywords: []string{"pemeriksaan"},
		scene:    "a medical clipboard checklist icon with a stethoscope",
	},
	{
		keywords: []string{"perempuan"},
		scene:    "a fresh red apple icon next to a glass of water",
	},
	{
		keywords: []string{"wanita"},
		scene:    "a fresh red apple icon next to a water bottle",
	},
	{
		keywords: []string{"ibu"},
		scene:    "a baby bottle icon next to a heart symbol",
	},
	{
		keywords: []string{"otak"},
		scene:    "a clean human brain silhouette icon",
	},
}

// Indonesian to English common medical concept mapping for diffusion visual accuracy
var indonesianMedicalTerms = map[string]string{
	"mcu":                "medical check-up screening icon",
	"pemeriksaan":        "medical diagnostic examination icon",
	"flu":                "respiratory flu protection icon",
	"super flu":          "viral respiratory flu prevention icon",
	"perempuan":          "women healthcare wellness icon",
	"wanita":             "women health nutrition icon",
	"ibu":                "maternal health care icon",
	"otak":               "brain cognitive health icon",
	"abu vulkanik":       "volcanic ash air protection mask icon",
	"saluran pernapasan": "human respiratory system mask icon",
	"pernapasan":         "respiratory health protection icon",
	"asma":               "asthma management inhaler icon",
	"tahi lalat":         "dermatological skin mole care icon",
	"perawatan kulit":    "dermatology skin care moisturizer icon",
	"kulit":              "dermatology skincare bottle icon",
	"sikat gigi":         "toothbrush dental hygiene icon",
	"gigi dan mulut":     "dental hygiene oral care icon",
	"gigi":               "dental healthcare tooth icon",
	"gula darah":         "blood glucose meter icon",
	"diabetes":           "diabetes blood sugar test kit icon",
	"jantung":            "cardiology heart stethoscope icon",
	"tekanan darah":      "blood pressure monitor cuff icon",
	"hipertensi":         "hypertension blood pressure icon",
	"ginjal":             "kidney renal hydration glass icon",
	"hati":               "liver health medical icon",
	"mata":               "ophthalmology eye examination chart icon",
	"makanan":            "healthy food nutrition apple icon",
	"nutrisi":            "clinical nutrition diet icon",
	"gizi":               "nutrition health icon",
	"anak":               "pediatric healthcare child mask icon",
	"bayi":               "infant healthcare baby bottle icon",
	"lansia":             "elderly healthcare cane icon",
	"obat":               "medical prescription pill bottle icon",
	"herbal":             "natural medicinal herbs bowl icon",
	"rumah sakit":        "modern medical hospital cross icon",
	"dokter":             "professional healthcare physician icon",
	"virus":              "viral infection prevention icon",
	"bakteri":            "bacterial infection prevention icon",
	"imunitas":           "immune system wellness shield icon",
	"daya tahan tubuh":   "immune system health shield icon",
	"infeksi":            "medical infection care icon",
	"olahraga":           "healthy physical fitness sneaker icon",
	"tidur":              "healthy sleep pillow moon icon",
	"stress":             "mental wellness stress reduction icon",
	"mental":             "mental health wellness icon",
	"kolesterol":         "cholesterol management heart icon",
	"dapur":              "clean kitchen food safety icon",
	"higienis":           "hygienic sanitary standards icon",
	"sanitasi":           "sanitation public health icon",
}

// BuildImagePrompt constructs a high-quality, medically appropriate image prompt
// from a paraphrased article title and optional category.
func BuildImagePrompt(title, category string) string {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Medical health journalism"
	}

	// 1. Strip clickbait numbering prefix (e.g. "13 Langkah ...", "5 Cara ...")
	lowerTitle := strings.ToLower(cleanTitle)
	strippedTitle := leadingNumberReg.ReplaceAllString(lowerTitle, "")
	strippedTitle = strings.TrimSpace(strippedTitle)
	if strippedTitle == "" {
		strippedTitle = lowerTitle
	}

	combinedSearch := strings.ToLower(cleanTitle + " " + category)

	// 2. Check compound specific scene rules first (highest accuracy)
	for _, rule := range specificSceneRules {
		matchedAll := true
		for _, kw := range rule.keywords {
			if !strings.Contains(combinedSearch, kw) {
				matchedAll = false
				break
			}
		}
		if matchedAll {
			return formatPrompt(strippedTitle + ", " + rule.scene)
		}
	}

	// 3. Fallback to dictionary keyword extraction
	var themes []string
	for indoTerm, engTheme := range indonesianMedicalTerms {
		if strings.Contains(combinedSearch, indoTerm) {
			themes = append(themes, engTheme)
			if len(themes) >= 2 {
				break
			}
		}
	}

	var baseScene string
	if len(themes) > 0 {
		baseScene = strippedTitle + ", featuring " + strings.Join(themes, ", ")
	} else {
		baseScene = strippedTitle + ", medical health"
	}

	return formatPrompt(baseScene)
}

func formatPrompt(scene string) string {
	const (
		stylePrefix = "clean minimalist educational flat vector illustration, "
		styleSuffix = ", simple composition, white background, high quality, no text, no watermark, 2d flat vector"
	)

	prompt := strings.TrimSpace(scene)
	lowerP := strings.ToLower(prompt)
	if !strings.HasPrefix(lowerP, "clean minimalist") && !strings.HasPrefix(lowerP, "pure flat") && !strings.HasPrefix(lowerP, "simple editorial") && !strings.HasPrefix(lowerP, "a simple minimalist") && !strings.HasPrefix(lowerP, "simple minimalist") {
		prompt = stylePrefix + prompt
	}
	prompt += styleSuffix
	prompt = multiSpaceReg.ReplaceAllString(prompt, " ")
	return strings.TrimSpace(prompt)
}
