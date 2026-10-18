package extraction

import "testing"

type stubReg struct {
	internal map[string]bool
}

func (s stubReg) ForContentType(ct string, mode Mode) (Extractor, bool) {
	if mode != ModeInternal {
		return nil, false
	}
	return nil, s.internal[normalizeContentType(ct)]
}

func (s stubReg) SupportedContentTypes(mode Mode) []string { return nil }

func TestRouteAuto(t *testing.T) {
	reg := stubReg{internal: map[string]bool{
		"application/pdf": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
		"text/plain":    true,
		"text/markdown": true,
		"image/png":     true,
		"image/jpeg":    true,
	}}
	cases := []struct {
		ct, name string
		want     Mode
	}{
		{"application/pdf", "a.pdf", ModeInternal},
		{"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "a.docx", ModeInternal},
		{"text/markdown", "a.md", ModeInternal},
		{"image/png", "a.png", ModeInternal},
		{"image/jpeg", "photo.jpg", ModeInternal},
		{"application/msword", "legacy.doc", ModeTika},
		{"", "legacy.doc", ModeTika},
		{"application/octet-stream", "mail.eml", ModeTika},
		{"message/rfc822", "mail.eml", ModeTika},
		{"", "a.pdf", ModeInternal},
		{"application/octet-stream", "sheet.xlsx", ModeInternal},
		{"", "notes.txt", ModeInternal},
	}
	for _, tc := range cases {
		got := RouteAuto(tc.ct, tc.name, reg)
		if got != tc.want {
			t.Errorf("RouteAuto(%q,%q)=%s want %s", tc.ct, tc.name, got, tc.want)
		}
	}
}

func TestInternalCapable_nilRegistry(t *testing.T) {
	if InternalCapable("application/pdf", "a.pdf", nil) {
		t.Fatal("nil registry with known MIME must be false")
	}
	if !InternalCapable("", "a.pdf", nil) {
		t.Fatal("extension fallback must work with nil registry")
	}
}

func TestInternalCapableDocNever(t *testing.T) {
	reg := stubReg{internal: map[string]bool{"application/msword": true}}
	if InternalCapable("application/msword", "x.doc", reg) {
		t.Fatal(".doc must not be internal-capable")
	}
}
