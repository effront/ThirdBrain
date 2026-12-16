package ingestion

import "strings"

var portugueseWords = map[string]struct{}{
	"de": {}, "da": {}, "do": {}, "das": {}, "dos": {},
	"nao": {}, "que": {}, "com": {}, "para": {}, "uma": {},
	"sao": {}, "tambem": {}, "seguranca": {}, "vulnerabilidade": {},
	"como": {}, "mais": {}, "este": {}, "esta": {}, "pelo": {},
	"pela": {}, "foram": {}, "pode": {}, "sobre": {}, "entre": {},
	"quando": {}, "seus": {}, "suas": {}, "ainda": {}, "muito": {},
	"depois": {}, "isso": {}, "ela": {}, "ele": {}, "nos": {},
	"voce": {}, "tem": {}, "sem": {}, "cada": {}, "esse": {},
	"essa": {}, "num": {}, "numa": {}, "apenas": {},
	"deve": {}, "onde": {}, "sendo": {}, "todos": {}, "todas": {},
	"outros": {}, "outras": {}, "havia": {},
}

var englishWords = map[string]struct{}{
	"the": {}, "is": {}, "are": {}, "was": {}, "were": {},
	"have": {}, "has": {}, "had": {}, "been": {}, "being": {},
	"will": {}, "would": {}, "could": {}, "should": {}, "shall": {},
	"which": {}, "that": {}, "this": {}, "these": {}, "those": {},
	"with": {}, "from": {}, "into": {}, "through": {}, "during": {},
	"before": {}, "after": {}, "above": {}, "below": {}, "between": {},
	"under": {}, "again": {}, "further": {}, "then": {}, "once": {},
	"here": {}, "there": {}, "when": {}, "where": {}, "why": {},
	"how": {}, "each": {}, "every": {}, "both": {}, "other": {},
	"some": {}, "such": {}, "only": {}, "than": {}, "very": {},
}

const languageThreshold = 0.03

// DetectLanguage returns "pt" for Portuguese, "en" for English,
// or "und" for undetermined/mixed content.
func DetectLanguage(text string) string {
	words := strings.Fields(strings.ToLower(text))
	total := len(words)
	if total == 0 {
		return "und"
	}

	ptCount := 0
	enCount := 0
	for _, w := range words {
		cleaned := stripPunctuation(w)
		if _, ok := portugueseWords[cleaned]; ok {
			ptCount++
		}
		if _, ok := englishWords[cleaned]; ok {
			enCount++
		}
	}

	ptRatio := float64(ptCount) / float64(total)
	enRatio := float64(enCount) / float64(total)

	if ptRatio > languageThreshold && ptRatio > enRatio {
		return "pt"
	}
	if enRatio > languageThreshold {
		return "en"
	}
	return "und"
}

// LanguageToTsConfig maps language codes to PostgreSQL text search configs.
func LanguageToTsConfig(lang string) string {
	switch lang {
	case "pt":
		return "portuguese"
	case "en":
		return "english"
	default:
		return "simple_unaccent"
	}
}

func stripPunctuation(w string) string {
	var b strings.Builder
	for _, r := range w {
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
