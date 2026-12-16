package ingestion

import "regexp"

// IdentifierMatch represents a security identifier found in text.
type IdentifierMatch struct {
	Type     string
	Value    string
	StartPos int
}

var (
	cvePattern  = regexp.MustCompile(`CVE-\d{4}-\d{4,}`)
	cwePattern  = regexp.MustCompile(`CWE-\d{1,}`)
	ghsaPattern = regexp.MustCompile(`GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}`)
	purlPattern = regexp.MustCompile(`pkg:[a-z]+/[^\s]+`)
)

// ExtractIdentifiers scans text for CVE, CWE, GHSA, and Package URL patterns.
func ExtractIdentifiers(text string) []IdentifierMatch {
	var matches []IdentifierMatch

	for _, m := range cvePattern.FindAllStringIndex(text, -1) {
		matches = append(matches, IdentifierMatch{
			Type:     "CVE",
			Value:    text[m[0]:m[1]],
			StartPos: m[0],
		})
	}
	for _, m := range cwePattern.FindAllStringIndex(text, -1) {
		matches = append(matches, IdentifierMatch{
			Type:     "CWE",
			Value:    text[m[0]:m[1]],
			StartPos: m[0],
		})
	}
	for _, m := range ghsaPattern.FindAllStringIndex(text, -1) {
		matches = append(matches, IdentifierMatch{
			Type:     "GHSA",
			Value:    text[m[0]:m[1]],
			StartPos: m[0],
		})
	}
	for _, m := range purlPattern.FindAllStringIndex(text, -1) {
		matches = append(matches, IdentifierMatch{
			Type:     "PURL",
			Value:    text[m[0]:m[1]],
			StartPos: m[0],
		})
	}

	return matches
}
