package extraction

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseTesseractTSV(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t100\t100\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t10\t10\t40\t12\t95.0\tFactura\n" +
		"5\t1\t1\t1\t1\t2\t55\t10\t40\t12\t91.0\t2026-001\n" +
		"5\t1\t1\t1\t2\t1\t10\t30\t40\t12\t88.0\tTotal:\n" +
		"5\t1\t1\t1\t2\t2\t55\t30\t40\t12\t94.0\t121,00\n"
	res := parseTesseractTSV([]byte(tsv))
	require.Equal(t, "Factura 2026-001\nTotal: 121,00", res.Text)
	require.Equal(t, 4, res.WordCount)
	require.InDelta(t, 92.0, res.MeanConfidence, 0.01)
}

func TestValidateOCRText(t *testing.T) {
	// Valid invoice with amounts and NIF
	ok, reason := ValidateOCRText(
		"Factura 2026-001 NIF B12345678 Base imponible 100,00 EUR IVA 21,00 EUR Total 121,00 EUR",
		94.0, 65.0,
	)
	require.True(t, ok, "unexpected failure: %s", reason)

	// High-confidence invoice (94%) that silently lost table amounts -> MUST fail rule validation
	ok, reason = ValidateOCRText(
		"Factura 2026-001 Cliente Ejemplo S.L. Base imponible IVA Total EUR",
		94.0, 65.0,
	)
	require.False(t, ok)
	require.Equal(t, "missing_numeric_amounts", reason)

	// Low confidence
	ok, reason = ValidateOCRText(
		"Este es un documento de texto normal sin importes ni identificadores.",
		52.0, 65.0,
	)
	require.False(t, ok)
	require.Contains(t, reason, "low_confidence")

	// Too few characters
	ok, reason = ValidateOCRText("Hola", 99.0, 65.0)
	require.False(t, ok)
	require.Contains(t, reason, "too_few_chars")

	// Corrupted IBAN
	ok, reason = ValidateOCRText(
		"Datos bancarios del proveedor: IBAN ---- ---- ---- para transferencias.",
		90.0, 65.0,
	)
	require.False(t, ok)
	require.Equal(t, "missing_or_corrupt_iban", reason)

	// Valid IBAN
	ok, reason = ValidateOCRText(
		"Datos bancarios del proveedor: IBAN ES91 2100 0418 4502 0005 1332 para transferencias.",
		90.0, 65.0,
	)
	require.True(t, ok, "unexpected failure: %s", reason)
}

func TestParseOCRConfigJSON_ModeDefaults(t *testing.T) {
	def := ParseOCRConfigJSON([]byte(`{}`))
	require.Equal(t, OCRModeTesseractThenVision, def.Mode)
	require.Equal(t, "spa", def.TesseractLang)
	require.Equal(t, 65.0, def.TesseractMinConfidence)

	custom := ParseOCRConfigJSON([]byte(`{"mode":"tesseract_only","tesseract_lang":"spa+eng","tesseract_min_confidence":75}`))
	require.Equal(t, OCRModeTesseractOnly, custom.Mode)
	require.Equal(t, "spa+eng", custom.TesseractLang)
	require.Equal(t, 75.0, custom.TesseractMinConfidence)

	bad := ParseOCRConfigJSON([]byte(`{"mode":"unknown"}`))
	require.Equal(t, OCRModeTesseractThenVision, bad.Mode)
}
