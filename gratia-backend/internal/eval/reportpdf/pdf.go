// Package reportpdf builds minimal single-page PDF text reports for eval runs.
// No third-party PDF dependency — Helvetica + literal PDF 1.4.
package reportpdf

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
)

const (
	pageW    = 612.0 // US Letter
	pageH    = 792.0
	marginL  = 48.0
	marginT  = 48.0
	fontSize = 10.0
	lineH    = 13.0
	maxLines = 52
)

// Doc is a simple multi-line text report.
type Doc struct {
	Title string
	Lines []string
}

// Render returns a PDF document as bytes.
func Render(d Doc) []byte {
	var content bytes.Buffer
	y := pageH - marginT
	writeText := func(s string, size float64, bold bool) {
		if y < marginT {
			return
		}
		esc := pdfEscape(s)
		font := "F1"
		if bold {
			font = "F2"
		}
		fmt.Fprintf(&content, "BT /%s %.1f Tf %.1f %.1f Td (%s) Tj ET\n", font, size, marginL, y, esc)
		y -= lineH
		if size > fontSize {
			y -= 4
		}
	}

	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = "Eval run report"
	}
	writeText(title, 14, true)
	writeText(strings.Repeat("-", 72), fontSize, false)

	n := 0
	for _, line := range d.Lines {
		for _, wrapped := range wrapLine(sanitizeLine(line), 95) {
			if n >= maxLines {
				writeText("… (truncated)", fontSize, false)
				goto done
			}
			writeText(wrapped, fontSize, false)
			n++
		}
	}
done:

	stream := content.Bytes()
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, 8)

	writeObj := func(id int, body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, fmt.Sprintf(
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>",
		pageW, pageH,
	))
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(6, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")

	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefPos)
	return out.Bytes()
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func sanitizeLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 32 || r > 126 {
			if unicode.IsSpace(r) {
				b.WriteByte(' ')
			} else {
				b.WriteByte('?')
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func wrapLine(s string, width int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{""}
	}
	if width <= 0 || len(s) <= width {
		return []string{s}
	}
	var out []string
	for len(s) > width {
		cut := width
		if i := strings.LastIndex(s[:width], " "); i > width/3 {
			cut = i
		}
		out = append(out, strings.TrimRight(s[:cut], " "))
		s = strings.TrimLeft(s[cut:], " ")
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}
