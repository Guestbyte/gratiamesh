package discovery

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanDocument_CSVEmployees(t *testing.T) {
	csv := "person_id,full_name,work_email,phone,dni,iban\nE-001,Ana Costa,ana@acme.example,+34 600 010 010,20123456A,ES9121000418450200051332\n"
	doc := DocumentInput{
		ID:            "doc-1",
		FileName:      "employees.csv",
		ContentType:   "text/csv",
		ExtractedText: csv,
	}
	findings := ScanDocument(doc)
	types := map[string]int{}
	for _, f := range findings {
		types[f.FindingType]++
	}
	require.GreaterOrEqual(t, types[FindingPII], 4)
	require.GreaterOrEqual(t, types[FindingGlossaryTerm], 1)
	require.GreaterOrEqual(t, types[FindingDataProductCandidate], 1)
}

func TestScanDocument_MarkdownHeading(t *testing.T) {
	text := "# Política de vacaciones\n\nLos empleados tienen 25 días.\nContacto: rrhh@acme.example\n"
	doc := DocumentInput{
		ID:            "doc-2",
		FileName:      "politica-vacaciones.md",
		ContentType:   "text/markdown",
		ExtractedText: text,
	}
	findings := ScanDocument(doc)
	var hasGlossary, hasEmail bool
	for _, f := range findings {
		if f.FindingType == FindingGlossaryTerm {
			term, _ := f.Payload["term"].(string)
			if strings.Contains(term, "pol") || strings.Contains(term, "vacaciones") {
				hasGlossary = true
			}
		}
		if f.FindingType == FindingPII {
			if f.Payload["pii_type"] == "email" {
				hasEmail = true
			}
		}
	}
	require.True(t, hasGlossary)
	require.True(t, hasEmail)
}

func TestNormalizeProfile(t *testing.T) {
	p, err := NormalizeProfile("Light")
	require.NoError(t, err)
	require.Equal(t, "lite", p)
	_, err = NormalizeProfile("invalid")
	require.Error(t, err)
}

func TestFingerprintDedupe(t *testing.T) {
	a := FingerprintKey("pii", "doc", "email", "a@b.com")
	b := FingerprintKey("pii", "doc", "email", "a@b.com")
	c := FingerprintKey("pii", "doc", "email", "c@d.com")
	require.Equal(t, a, b)
	require.NotEqual(t, a, c)
}
