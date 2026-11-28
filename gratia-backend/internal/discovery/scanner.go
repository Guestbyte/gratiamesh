package discovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	FindingPII                  = "pii"
	FindingGlossaryTerm         = "glossary_term"
	FindingDataProductCandidate = "data_product_candidate"
	FindingRelationship         = "relationship"

	DetectedRegex     = "regex"
	DetectedHeuristic = "heuristic"
	DetectedLLM       = "llm" // CHECK: discovery_findings_detected_by_check
)

// Candidate is one proposed finding before persistence.
type Candidate struct {
	FindingType string
	Payload     map[string]any
	Evidence    map[string]any
	Confidence  float32
	DetectedBy  string
	Fingerprint string
}

// FingerprintKey builds a stable dedupe key.
func FingerprintKey(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(h[:16])
}

// PayloadJSON marshals payload for sqlc.
func PayloadJSON(c Candidate) []byte {
	b, _ := json.Marshal(c.Payload)
	return b
}

// EvidenceJSON marshals evidence for sqlc.
func EvidenceJSON(c Candidate) []byte {
	b, _ := json.Marshal(c.Evidence)
	return b
}

// DocumentInput is the minimal doc view the scanner needs.
type DocumentInput struct {
	ID            string
	FileName      string
	ContentType   string
	ExtractedText string
}

// ScanDocument runs L0 (structural) + L1 (regex/headings) for one ready document.
func ScanDocument(doc DocumentInput) []Candidate {
	var out []Candidate
	name := strings.ToLower(strings.TrimSpace(doc.FileName))
	text := doc.ExtractedText
	ct := strings.ToLower(strings.TrimSpace(doc.ContentType))

	if isTabular(name, ct) {
		out = append(out, scanStructural(doc)...)
	}
	if strings.TrimSpace(text) != "" {
		out = append(out, scanText(doc)...)
	}
	return out
}

func isTabular(name, ct string) bool {
	if strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".json") {
		return true
	}
	return strings.Contains(ct, "csv") || strings.Contains(ct, "json")
}

func scanStructural(doc DocumentInput) []Candidate {
	name := strings.ToLower(doc.FileName)
	if strings.HasSuffix(name, ".csv") {
		return scanCSVColumns(doc)
	}
	if strings.HasSuffix(name, ".json") {
		return scanJSONKeys(doc)
	}
	return nil
}

func scanCSVColumns(doc DocumentInput) []Candidate {
	lines := strings.Split(doc.ExtractedText, "\n")
	if len(lines) == 0 {
		return nil
	}
	header := strings.TrimSpace(lines[0])
	if header == "" {
		return nil
	}
	cols := splitCSVHeader(header)
	if len(cols) == 0 {
		return nil
	}

	var out []Candidate
	baseName := strings.TrimSuffix(strings.ToLower(doc.FileName), ".csv")
	dpName := slugToken(baseName)
	if dpName != "" {
		out = append(out, Candidate{
			FindingType: FindingDataProductCandidate,
			Payload: map[string]any{
				"kind":   "tabular",
				"name":   dpName,
				"source": "csv",
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"columns":   cols,
			},
			Confidence:  0.85,
			DetectedBy:  DetectedHeuristic,
			Fingerprint: FingerprintKey(FindingDataProductCandidate, doc.ID, dpName),
		})
	}

	for _, col := range cols {
		colSlug := slugToken(col)
		if colSlug == "" {
			continue
		}
		if piiType := columnPIIType(col); piiType != "" {
			out = append(out, Candidate{
				FindingType: FindingPII,
				Payload: map[string]any{
					"pii_type":    piiType,
					"column_name": col,
				},
				Evidence: map[string]any{
					"file_name":   doc.FileName,
					"column_name": col,
				},
				Confidence:  0.9,
				DetectedBy:  DetectedHeuristic,
				Fingerprint: FingerprintKey(FindingPII, doc.ID, col, piiType),
			})
		}
		if glossaryTerm := columnGlossaryTerm(col); glossaryTerm != "" {
			out = append(out, Candidate{
				FindingType: FindingGlossaryTerm,
				Payload: map[string]any{
					"term": glossaryTerm,
				},
				Evidence: map[string]any{
					"file_name":   doc.FileName,
					"column_name": col,
				},
				Confidence:  0.8,
				DetectedBy:  DetectedHeuristic,
				Fingerprint: FingerprintKey(FindingGlossaryTerm, doc.ID, glossaryTerm),
			})
		}
	}
	return out
}

func scanJSONKeys(doc DocumentInput) []Candidate {
	var root map[string]any
	if err := json.Unmarshal([]byte(doc.ExtractedText), &root); err != nil {
		return nil
	}
	keys := jsonTopLevelKeys(root)
	if len(keys) == 0 {
		return nil
	}
	var out []Candidate
	baseName := strings.TrimSuffix(strings.ToLower(doc.FileName), ".json")
	dpName := slugToken(baseName)
	if dpName != "" {
		out = append(out, Candidate{
			FindingType: FindingDataProductCandidate,
			Payload: map[string]any{
				"kind":   "document",
				"name":   dpName,
				"source": "json",
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"keys":      keys,
			},
			Confidence:  0.75,
			DetectedBy:  DetectedHeuristic,
			Fingerprint: FingerprintKey(FindingDataProductCandidate, doc.ID, dpName),
		})
	}
	for _, key := range keys {
		if piiType := columnPIIType(key); piiType != "" {
			out = append(out, Candidate{
				FindingType: FindingPII,
				Payload: map[string]any{
					"pii_type": piiType,
					"field":    key,
				},
				Evidence: map[string]any{
					"file_name": doc.FileName,
					"field":     key,
				},
				Confidence:  0.85,
				DetectedBy:  DetectedHeuristic,
				Fingerprint: FingerprintKey(FindingPII, doc.ID, key, piiType),
			})
		}
	}
	return out
}

func scanText(doc DocumentInput) []Candidate {
	var out []Candidate
	text := doc.ExtractedText

	for _, m := range emailRegex.FindAllString(text, -1) {
		out = append(out, Candidate{
			FindingType: FindingPII,
			Payload: map[string]any{
				"pii_type": "email",
				"sample":   maskEmail(m),
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"pattern":   "email",
			},
			Confidence:  0.7,
			DetectedBy:  DetectedRegex,
			Fingerprint: FingerprintKey(FindingPII, doc.ID, "email", m),
		})
	}
	for _, m := range phoneRegex.FindAllString(text, -1) {
		out = append(out, Candidate{
			FindingType: FindingPII,
			Payload: map[string]any{
				"pii_type": "telefono",
				"sample":   maskPhone(m),
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"pattern":   "telefono",
			},
			Confidence:  0.65,
			DetectedBy:  DetectedRegex,
			Fingerprint: FingerprintKey(FindingPII, doc.ID, "telefono", m),
		})
	}
	for _, m := range dniRegex.FindAllString(text, -1) {
		out = append(out, Candidate{
			FindingType: FindingPII,
			Payload: map[string]any{
				"pii_type": "dni",
				"sample":   maskGeneric(m),
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"pattern":   "dni",
			},
			Confidence:  0.6,
			DetectedBy:  DetectedRegex,
			Fingerprint: FingerprintKey(FindingPII, doc.ID, "dni", m),
		})
	}

	for _, term := range extractMarkdownHeadings(text) {
		out = append(out, Candidate{
			FindingType: FindingGlossaryTerm,
			Payload: map[string]any{
				"term": term,
			},
			Evidence: map[string]any{
				"file_name": doc.FileName,
				"source":    "heading",
			},
			Confidence:  0.75,
			DetectedBy:  DetectedHeuristic,
			Fingerprint: FingerprintKey(FindingGlossaryTerm, doc.ID, term),
		})
	}
	return out
}

func splitCSVHeader(line string) []string {
	parts := strings.Split(line, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func jsonTopLevelKeys(root map[string]any) []string {
	if items, ok := root["items"].([]any); ok && len(items) > 0 {
		if row, ok := items[0].(map[string]any); ok {
			root = row
		}
	}
	keys := make([]string, 0, len(root))
	for k := range root {
		keys = append(keys, k)
	}
	return keys
}

func columnPIIType(col string) string {
	n := strings.ToLower(col)
	switch {
	case strings.Contains(n, "email"):
		return "email"
	case strings.Contains(n, "phone") || strings.Contains(n, "telefono") || strings.Contains(n, "mobile"):
		return "telefono"
	case n == "dni" || strings.Contains(n, "tax_id") || strings.Contains(n, "nif"):
		return "dni"
	case strings.Contains(n, "iban"):
		return "iban"
	case strings.Contains(n, "card"):
		return "tarjeta"
	case strings.Contains(n, "birth"):
		return "fecha_nacimiento"
	case strings.Contains(n, "address") || strings.Contains(n, "postal") || strings.Contains(n, "city") && strings.Contains(n, "line"):
		return "direccion"
	case n == "full_name" || n == "name" && !strings.Contains(n, "file"):
		return "nombre"
	case strings.Contains(n, "address_line") || strings.Contains(n, "address"):
		return "direccion"
	default:
		return ""
	}
}

func columnGlossaryTerm(col string) string {
	n := slugToken(col)
	switch n {
	case "customer_id", "customer":
		return "customer"
	case "product_id", "sku", "product":
		return "product"
	case "order_id", "order":
		return "order"
	case "person_id", "employee_id", "employee":
		return "employee"
	case "order_line", "line_id":
		return "order_line"
	default:
		if strings.HasSuffix(n, "_id") && len(n) > 3 {
			return strings.TrimSuffix(n, "_id")
		}
		return ""
	}
}

func slugToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return strings.Trim(s, "_")
}

func extractMarkdownHeadings(text string) []string {
	var terms []string
	seen := map[string]struct{}{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimLeft(line, "#")
		line = strings.TrimSpace(line)
		if line == "" || len(line) > 80 {
			continue
		}
		term := slugToken(line)
		if term == "" || len(term) < 3 {
			continue
		}
		if _, ok := seen[term]; ok {
			continue
		}
		seen[term] = struct{}{}
		terms = append(terms, term)
	}
	return terms
}

func maskEmail(s string) string {
	at := strings.Index(s, "@")
	if at <= 1 {
		return "***@***"
	}
	return s[:1] + "***" + s[at:]
}

func maskPhone(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return s[:3] + "***" + s[len(s)-2:]
}

func maskGeneric(s string) string {
	if len(s) <= 3 {
		return "***"
	}
	return s[:2] + "***"
}

// NormalizeProfile maps UI/API aliases to stored profile.
func NormalizeProfile(p string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "", "off":
		return "off", nil
	case "lite", "light":
		return "lite", nil
	case "standard":
		return "standard", nil
	case "deep":
		return "deep", nil
	default:
		return "", fmt.Errorf("discovery_profile must be one of off|lite|standard|deep")
	}
}

// ProfileRunsDiscovery returns true when post-ingest discovery should run.
func ProfileRunsDiscovery(profile string) bool {
	switch profile {
	case "lite", "standard", "deep":
		return true
	default:
		return false
	}
}

// EffectiveScanProfile returns the scan tier for L0+L1 (standard/deep degrade to lite until L2/L3).
func EffectiveScanProfile(profile string) string {
	switch profile {
	case "standard", "deep":
		return "lite"
	default:
		return profile
	}
}
